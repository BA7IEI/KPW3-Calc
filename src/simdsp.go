//go:build !device

package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
)

// simDisplay fakes the panel in memory so layout, stroke rendering and the
// refresh scheduler can be exercised on a development machine. It records every
// update it is asked to perform, which is what makes the partial-refresh
// strategy verifiable without hardware.
type updateRecord struct {
	R    Rect
	Wave string
	Full bool
}

type simDisplay struct {
	w, h, stride int
	fb           []byte
	wave         map[string]uint32
	log          []updateRecord
}

func newDisplay(cfg *Config) (Display, error) {
	w, h := 1072, 1448
	if cfg.Width > 0 {
		w = cfg.Width
	}
	if cfg.Height > 0 {
		h = cfg.Height
	}
	stride := (w + 63) &^ 63
	d := &simDisplay{
		w: w, h: h, stride: stride,
		fb: make([]byte, stride*h),
		wave: map[string]uint32{
			"init": 0, "du": 1, "gc16": 2, "gl16": 3,
			"reagl": 4, "reagld": 5, "du4": 7, "gl4": 7,
		},
	}
	for i := range d.fb {
		d.fb[i] = 0xFF
	}
	return d, nil
}

func (d *simDisplay) Geometry() (int, int, int) { return d.w, d.h, d.stride }
func (d *simDisplay) Raw() []byte               { return d.fb }
func (d *simDisplay) Blit(s *Surface, r Rect)   { s.BlitTo(d.fb, d.stride, r) }

func (d *simDisplay) WaveformIndex(name string) uint32 {
	if v, ok := d.wave[name]; ok {
		return v
	}
	return 2
}

func (d *simDisplay) Update(r Rect, waveform string, full bool) error {
	d.log = append(d.log, updateRecord{R: r, Wave: waveform, Full: full})
	return nil
}

func (d *simDisplay) Describe() string {
	return fmt.Sprintf("simulated framebuffer %dx%d stride=%d (no hardware, updates are recorded only)", d.w, d.h, d.stride)
}

func (d *simDisplay) Close() error { return nil }

// newInput has no hardware to talk to in the simulator build; --demo supplies
// the scripted events instead.
func newInput(cfg *Config, w, h int) (Input, error) {
	return newScriptInput(nil), nil
}

// deviceControls: the simulator must never shell out to lipc or restart a
// framework that does not exist on the build machine.
func deviceControls() bool { return false }

// SeedHome paints something that has the same shape as the KPW3 shelf: a
// status bar, a toolbar, and book covers below. The point is the top strip --
// it is what the snapshot check inspects, and the exit path has to put it back
// byte for byte.
func (d *simDisplay) SeedHome() {
	for i := range d.fb {
		d.fb[i] = 0xFF
	}
	set := func(x, y, w, h int, v byte) {
		for yy := y; yy < y+h && yy < d.h; yy++ {
			row := d.fb[yy*d.stride : yy*d.stride+d.w]
			for xx := x; xx < x+w && xx < d.w; xx++ {
				row[xx] = v
			}
		}
	}
	set(880, 10, 150, 20, 0x00) // clock
	set(20, 12, 22, 16, 0x30)   // wifi
	set(60, 12, 30, 16, 0x30)   // battery
	for i := 0; i < 6; i++ {    // shelf toolbar buttons
		set(40+i*170, 70, 120, 14, 0x20)
		set(40+i*170, 110, 60, 10, 0x60)
	}
	set(60, 200, 380, 24, 0x40) // section title
	for i := 0; i < 4; i++ {    // book covers
		set(60+i*250, 260, 200, 300, 0x90)
		set(60+i*250, 580, 140, 14, 0x50)
	}
}

// SnapshotPNG writes what the panel would currently show.
func (d *simDisplay) SnapshotPNG(path string) error {
	img := image.NewGray(image.Rect(0, 0, d.w, d.h))
	for y := 0; y < d.h; y++ {
		copy(img.Pix[y*d.w:(y+1)*d.w], d.fb[y*d.stride:y*d.stride+d.w])
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

// UpdateMapPNG draws how many times each pixel was physically refreshed. A
// good strategy leaves the canvas almost white and only darkens the strokes and
// the buttons that actually changed.
func (d *simDisplay) UpdateMapPNG(path string) error {
	counts := make([]uint16, d.w*d.h)
	for _, u := range d.log {
		r := u.R.Clamp(d.w, d.h)
		for y := r.Y; y < r.Y+r.H; y++ {
			row := y * d.w
			for x := r.X; x < r.X+r.W; x++ {
				counts[row+x]++
			}
		}
	}
	shade := []uint8{0xFF, 0xC8, 0x98, 0x68, 0x38, 0x10}
	img := image.NewGray(image.Rect(0, 0, d.w, d.h))
	for i, c := range counts {
		if int(c) >= len(shade) {
			c = uint16(len(shade) - 1)
		}
		img.Pix[i] = shade[c]
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func (d *simDisplay) UpdateLog() []string {
	out := make([]string, 0, len(d.log))
	for _, u := range d.log {
		kind := "partial"
		if u.Full {
			kind = "full"
		}
		out = append(out, fmt.Sprintf("%-7s %-6s %4dx%-4d @%4d,%-4d area=%d",
			kind, u.Wave, u.R.W, u.R.H, u.R.X, u.R.Y, u.R.Area()))
	}
	return out
}
