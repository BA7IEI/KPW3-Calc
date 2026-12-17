//go:build device

package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type evdevInput struct {
	fd   int
	ch   chan TouchEvent
	done chan struct{}

	recSize int
	w, h    int

	minX, maxX, minY, maxY int
	swapXY, mirrorX, mirrorY bool
	grabbed                bool

	dec *mtDecoder

	// onRaw, when set, sees every raw event before it is interpreted.
	onRaw func(typ, code uint16, val int32)
}

func findTouchDevice() string {
	for n := 0; n < 8; n++ {
		b, err := os.ReadFile(fmt.Sprintf("/sys/class/input/event%d/device/name", n))
		if err != nil {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(string(b)))
		for _, k := range []string{"touch", "cyttsp", "zforce", "goodix", "ft5", "eeti"} {
			if strings.Contains(name, k) {
				return fmt.Sprintf("/dev/input/event%d", n)
			}
		}
	}
	return ""
}

func newInput(cfg *Config, w, h int) (Input, error) {
	dev := cfg.TouchDevice
	if dev == "" {
		dev = findTouchDevice()
	}
	if dev == "" {
		return nil, fmt.Errorf("no touch device found (set touch_device in config.ini)")
	}
	// O_NONBLOCK so the reader can notice shutdown instead of blocking forever.
	fd, err := syscall.Open(dev, syscall.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", dev, err)
	}

	in := &evdevInput{
		fd: fd, ch: make(chan TouchEvent, 512), done: make(chan struct{}),
		w: w, h: h,
		swapXY: cfg.SwapXY, mirrorX: cfg.MirrorX, mirrorY: cfg.MirrorY,
	}
	if runtime.GOARCH == "arm64" || runtime.GOARCH == "amd64" {
		in.recSize = 24 // 16-byte timeval + 2 + 2 + 4
	} else {
		in.recSize = 16 // 8-byte timeval + 2 + 2 + 4
	}

	in.readAbs(absMTPositionX, &in.minX, &in.maxX)
	in.readAbs(absMTPositionY, &in.minY, &in.maxY)
	in.dec = newMTDecoder(16, in.mapXY, in.emit)

	if cfg.GrabTouch {
		one := 1
		if err := ioctl(fd, ioc(1, 'E', 0x90, 4), unsafe.Pointer(&one)); err == nil {
			in.grabbed = true
		}
	}

	go in.readLoop()
	return in, nil
}

func (in *evdevInput) readAbs(code uint16, min, max *int) {
	var ai [24]byte
	if err := ioctl(in.fd, ioc(2, 'E', uint32(0x40+int(code)), 24), unsafe.Pointer(&ai[0])); err != nil {
		return
	}
	*min = int(int32(binary.LittleEndian.Uint32(ai[4:])))
	*max = int(int32(binary.LittleEndian.Uint32(ai[8:])))
}

func (in *evdevInput) readLoop() {
	defer close(in.ch)
	buf := make([]byte, in.recSize*64)
	for {
		select {
		case <-in.done:
			return
		default:
		}
		n, err := syscall.Read(in.fd, buf)
		if err != nil {
			if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
				time.Sleep(4 * time.Millisecond)
				continue
			}
			return
		}
		if n < in.recSize {
			time.Sleep(4 * time.Millisecond)
			continue
		}
		for off := 0; off+in.recSize <= n; off += in.recSize {
			in.parse(buf[off : off+in.recSize])
		}
	}
}

func (in *evdevInput) parse(b []byte) {
	off := in.recSize - 8 // type(2) + code(2) + value(4)
	typ := binary.LittleEndian.Uint16(b[off:])
	code := binary.LittleEndian.Uint16(b[off+2:])
	val := int32(binary.LittleEndian.Uint32(b[off+4:]))
	if in.onRaw != nil {
		in.onRaw(typ, code, val)
	}
	in.dec.handle(typ, code, val)
}

func (in *evdevInput) mapXY(rx, ry int) (int, int) {
	x, y := rx, ry
	if in.swapXY {
		x, y = y, x
	}
	if in.maxX > in.minX {
		x = (x-in.minX)*(in.w-1)/(in.maxX-in.minX)
	}
	if in.maxY > in.minY {
		y = (y-in.minY)*(in.h-1)/(in.maxY-in.minY)
	}
	if in.mirrorX {
		x = in.w - 1 - x
	}
	if in.mirrorY {
		y = in.h - 1 - y
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	if x >= in.w {
		x = in.w - 1
	}
	if y >= in.h {
		y = in.h - 1
	}
	return x, y
}

func (in *evdevInput) emit(kind, x, y int) {
	select {
	case in.ch <- TouchEvent{Kind: kind, X: x, Y: y}:
	case <-in.done:
	}
}

func (in *evdevInput) Events() <-chan TouchEvent { return in.ch }

func (in *evdevInput) SetRawLogger(f func(typ, code uint16, val int32)) { in.onRaw = f }

func (in *evdevInput) Name() string {
	if in.grabbed {
		return "evdev (exclusive grab)"
	}
	return "evdev (shared)"
}

func (in *evdevInput) Describe() string {
	return fmt.Sprintf("touch evdev, records=%d bytes, ABS_MT_POSITION_X=%d..%d Y=%d..%d, screen=%dx%d, grab=%v",
		in.recSize, in.minX, in.maxX, in.minY, in.maxY, in.w, in.h, in.grabbed)
}

func (in *evdevInput) Close() error {
	if in.grabbed {
		zero := 0
		ioctl(in.fd, ioc(1, 'E', 0x90, 4), unsafe.Pointer(&zero))
		in.grabbed = false
	}
	close(in.done)
	if in.fd >= 0 {
		syscall.Close(in.fd)
		in.fd = -1
	}
	return nil
}
