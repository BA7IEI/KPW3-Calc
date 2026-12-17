//go:build device

package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	fbGetVarScreeninfo = 0x4600
	fbGetFixScreeninfo = 0x4602

	waveformSysfs = "/sys/devices/platform/imx_epdc_fb/mxc_epdc_waveform_modes"
)

func ioc(dir, typ, nr, size uint32) uint32 {
	return (dir << 30) | (size << 16) | (typ << 8) | nr
}

func ioctl(fd int, req uint32, arg unsafe.Pointer) error {
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), uintptr(req), uintptr(arg))
	if e != 0 {
		return e
	}
	return nil
}

func le32(b []byte) uint32 { return binary.LittleEndian.Uint32(b) }

// updateVariant is one of the mxcfb_update_data layouts Amazon has shipped.
// The ioctl number encodes the struct size, so each variant needs its own
// number *and* its own field order -- they are not interchangeable.
type updateVariant struct {
	name  string
	size  uint32
	fill  func(b []byte, top, left, w, h, waveform, mode, marker uint32)
}

func putU32(b []byte, off int, v uint32) { binary.LittleEndian.PutUint32(b[off:], v) }

// legacy72 is the layout this firmware accepts (verified on device): the
// hist_* fields sit between update_marker and temp.
func legacy72Fill(b []byte, top, left, w, h, waveform, mode, marker uint32) {
	putU32(b, 0, top)
	putU32(b, 4, left)
	putU32(b, 8, w)
	putU32(b, 12, h)
	putU32(b, 16, waveform)
	putU32(b, 20, mode)
	putU32(b, 24, marker)
	putU32(b, 28, 0)      // hist_bw_waveform_mode
	putU32(b, 32, 0)      // hist_gray_waveform_mode
	putU32(b, 36, 0x1000) // temp = TEMP_USE_AMBIENT
	putU32(b, 40, 0)      // flags
	// 44..72: alt_buffer_data, left zeroed
}

// rex80/zelda88 move temp/flags right after update_marker and append the
// hist_* fields after alt_buffer_data.
func rexFill(b []byte, top, left, w, h, waveform, mode, marker uint32) {
	putU32(b, 0, top)
	putU32(b, 4, left)
	putU32(b, 8, w)
	putU32(b, 12, h)
	putU32(b, 16, waveform)
	putU32(b, 20, mode)
	putU32(b, 24, marker)
	putU32(b, 28, 0x1000) // temp
	putU32(b, 32, 0)      // flags
	putU32(b, 36, 0)      // dither_mode
	putU32(b, 40, 0)      // quant_bit
	// 44..72: alt_buffer_data
	putU32(b, 72, 0) // hist_bw_waveform_mode
	putU32(b, 76, 0) // hist_gray_waveform_mode
}

var updateVariants = []updateVariant{
	{"legacy72", 72, legacy72Fill},
	{"rex80", 80, rexFill},
	{"zelda88", 88, rexFill},
}

type fbDisplay struct {
	fd      int
	fb      []byte
	w, h    int
	stride  int
	wave    map[string]uint32
	variant updateVariant
	marker  uint32
}

func newDisplay(cfg *Config) (Display, error) {
	fd, err := syscall.Open("/dev/fb0", syscall.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/fb0: %w", err)
	}

	var vinfo [160]byte
	if err := ioctl(fd, fbGetVarScreeninfo, unsafe.Pointer(&vinfo[0])); err != nil {
		syscall.Close(fd)
		return nil, fmt.Errorf("FBIOGET_VSCREENINFO: %w", err)
	}
	w := int(le32(vinfo[0:]))
	h := int(le32(vinfo[4:]))
	bpp := int(le32(vinfo[24:]))
	if cfg.Width > 0 {
		w = cfg.Width
	}
	if cfg.Height > 0 {
		h = cfg.Height
	}
	if bpp != 8 {
		syscall.Close(fd)
		return nil, fmt.Errorf("framebuffer is %d bpp, this app needs 8 bpp grey", bpp)
	}

	var finfo [160]byte
	stride := 0
	smemLen := 0
	if err := ioctl(fd, fbGetFixScreeninfo, unsafe.Pointer(&finfo[0])); err == nil {
		stride = int(le32(finfo[44:])) // line_length on 32-bit
		smemLen = int(le32(finfo[20:]))
	}
	if stride < w || stride > w*4 {
		stride = (w + 63) &^ 63
	}
	if smemLen > 0 && smemLen < stride*h {
		// Trust the smaller mapping; we only ever touch the visible page.
		stride = smemLen / h
		if stride < w {
			syscall.Close(fd)
			return nil, fmt.Errorf("framebuffer too small: smem_len=%d for %dx%d", smemLen, w, h)
		}
	}

	length := stride * h
	fb, err := syscall.Mmap(fd, 0, length, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		syscall.Close(fd)
		return nil, fmt.Errorf("mmap /dev/fb0 (%d bytes): %w", length, err)
	}

	d := &fbDisplay{fd: fd, fb: fb, w: w, h: h, stride: stride, wave: loadWaveforms()}

	// Probe which update ioctl this firmware accepts. A wrong variant returns
	// EINVAL; the first one that succeeds is used for the rest of the run.
	probeErr := error(nil)
	for _, v := range updateVariants {
		buf := make([]byte, 88)
		v.fill(buf, 0, 0, 8, 8, d.WaveformIndex("du"), 0, 1)
		req := ioc(1, 'F', 0x2E, v.size)
		if err := ioctl(fd, req, unsafe.Pointer(&buf[0])); err != nil {
			probeErr = err
			continue
		}
		d.variant = v
		break
	}
	if d.variant.fill == nil {
		syscall.Munmap(fb)
		syscall.Close(fd)
		return nil, fmt.Errorf("no MXCFB_SEND_UPDATE variant accepted (last error: %v)", probeErr)
	}
	d.marker = 1
	return d, nil
}

// loadWaveforms reads the panel's own name -> index table. The indices differ
// between panels (on this KPW3 gl16 is 3, not the commonly quoted 5), so they
// are never hardcoded.
func loadWaveforms() map[string]uint32 {
	wave := map[string]uint32{
		"init": 0, "du": 1, "gc16": 2, "gl16": 3, "reagl": 4, "reagld": 5,
		"du4": 7, "gl4": 7, "gc4": 2, "gl16f": 3, "gc16f": 2, "gl16inv": 2,
	}
	b, err := os.ReadFile(waveformSysfs)
	if err != nil {
		return wave
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		i := strings.Index(line, ":")
		if i <= 0 {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(line[:i]))
		val := strings.TrimSpace(line[i+1:])
		if v, err := strconv.ParseUint(val, 0, 32); err == nil {
			wave[name] = uint32(v)
		}
	}
	return wave
}

func (d *fbDisplay) Geometry() (int, int, int) { return d.w, d.h, d.stride }
func (d *fbDisplay) Raw() []byte               { return d.fb }

func (d *fbDisplay) Blit(s *Surface, r Rect) { s.BlitTo(d.fb, d.stride, r) }

func (d *fbDisplay) WaveformIndex(name string) uint32 {
	if v, ok := d.wave[name]; ok {
		return v
	}
	if v, ok := d.wave["gc16"]; ok {
		return v
	}
	return 2
}

func (d *fbDisplay) Update(r Rect, waveform string, full bool) error {
	r = r.Clamp(d.w, d.h)
	if r.Empty() {
		return nil
	}
	mode := uint32(0) // UPDATE_MODE_PARTIAL
	if full {
		mode = 1 // UPDATE_MODE_FULL
	}
	d.marker++
	if d.marker == 0 {
		d.marker = 1
	}
	buf := make([]byte, 88)
	d.variant.fill(buf, uint32(r.Y), uint32(r.X), uint32(r.W), uint32(r.H),
		d.WaveformIndex(waveform), mode, d.marker)
	return ioctl(d.fd, ioc(1, 'F', 0x2E, d.variant.size), unsafe.Pointer(&buf[0]))
}

func (d *fbDisplay) Describe() string {
	return fmt.Sprintf("framebuffer %dx%d stride=%d 8bpp grey, update ioctl=%s (0x%08X), waveforms=%v",
		d.w, d.h, d.stride, d.variant.name, ioc(1, 'F', 0x2E, d.variant.size), d.wave)
}

func (d *fbDisplay) Close() error {
	if d.fb != nil {
		syscall.Munmap(d.fb)
		d.fb = nil
	}
	if d.fd >= 0 {
		syscall.Close(d.fd)
		d.fd = -1
	}
	return nil
}

// deviceControls reports whether lipc/framework calls make sense in this build.
func deviceControls() bool { return true }
