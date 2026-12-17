package main

import (
	"bytes"
	"fmt"
	"time"
)

// The shelf's top strip is special. appmgrd repaints the content area
// (y >= 164) whenever it likes, but it never touches the status bar and the
// shelf toolbar above it. That makes the strip the one thing we cannot repair
// by asking the framework to redraw: whatever we leave there is what the user
// is stuck with.
//
// So the snapshot we take at start -- the picture we intend to put back on
// exit -- is only trustworthy if the strip already looked like finished
// chrome. A home screen that was still being painted, or a strip covered by
// book-cover artwork, both fail this test and are refused.

// inkLevel is the grey value below which a pixel counts as ink. The shelf's
// status bar and toolbar are sparse line art on white; imagery fills the strip
// far more densely than this.
const inkLevel = 0xC0

// bandInk returns the percentage of inked pixels in rows [y0, y1).
func bandInk(buf []byte, stride, w, y0, y1 int) float64 {
	if stride <= 0 || w <= 0 {
		return 0
	}
	rows := len(buf) / stride
	if y0 < 0 {
		y0 = 0
	}
	if y1 > rows {
		y1 = rows
	}
	if y1 <= y0 {
		return 0
	}
	inked, total := 0, 0
	for y := y0; y < y1; y++ {
		row := buf[y*stride : y*stride+w]
		for _, v := range row {
			total++
			if v < inkLevel {
				inked++
			}
		}
	}
	if total == 0 {
		return 0
	}
	return 100 * float64(inked) / float64(total)
}

// chromeVerdict decides whether the strip looks like a finished shelf.
//
// Measured on this KPW3: a settled home screen inks about 8% of the strip,
// while a strip that was captured mid-paint or that shows cover artwork inks
// 60-80%, and a blank strip inks 0%. The accepted window sits between "there
// is something there" and "that is not interface chrome".
func chromeVerdict(buf []byte, stride, w, top, rows int, minInk, maxInk float64) (bool, string) {
	if top <= 0 || rows <= 0 {
		return false, fmt.Sprintf("chrome band not configured (chrome_top=%d chrome_rows=%d)", top, rows)
	}
	if stride <= 0 || w <= 0 || len(buf) < stride*(top+rows) {
		return false, fmt.Sprintf("buffer too small: %d bytes for stride=%d width=%d band=%d rows",
			len(buf), stride, w, top+rows)
	}
	status := bandInk(buf, stride, w, 0, top)
	tool := bandInk(buf, stride, w, top, top+rows)
	ok := status >= minInk && status <= maxInk && tool >= minInk && tool <= maxInk
	return ok, fmt.Sprintf(
		"status bar rows 0..%d = %.2f%% ink, toolbar rows %d..%d = %.2f%% ink (accepted %.1f%%..%.1f%%)",
		top-1, status, top, top+rows-1, tool, minInk, maxInk)
}

// waitStable waits until two samples of the framebuffer taken `interval`
// apart are byte-identical, which means the framework has stopped repainting.
// maxWait <= 0 means "compare once and give up".
//
// read is a function rather than a slice so the behaviour can be tested
// without a goroutine racing the framebuffer.
func waitStable(read func() []byte, interval, maxWait time.Duration) bool {
	if interval <= 0 {
		interval = 500 * time.Millisecond
	}
	deadline := time.Now().Add(maxWait)
	for {
		before := append([]byte(nil), read()...)
		time.Sleep(interval)
		after := read()
		if len(before) == len(after) && bytes.Equal(before, after) {
			return true
		}
		if maxWait <= 0 || time.Now().After(deadline) {
			return false
		}
	}
}
