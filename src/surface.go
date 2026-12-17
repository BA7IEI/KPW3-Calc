package main

import "math"

// Surface is the authoritative full-screen backing store. Everything the panel
// shows is composed here first; the framebuffer is only ever a mirror of a
// region of this buffer, which is what makes partial refresh safe.
type Surface struct {
	W, H int
	px   []byte // W*H, 8bpp grey, 0x00 = black, 0xFF = white

	// ClipTop keeps strokes out of the toolbar: nothing painted with Stamp or
	// Stroke may land above this row.
	ClipTop int
}

func NewSurface(w, h int) *Surface {
	s := &Surface{W: w, H: h, px: make([]byte, w*h)}
	s.Fill(0xFF)
	return s
}

func (s *Surface) Fill(v byte) {
	for i := range s.px {
		s.px[i] = v
	}
}

func (s *Surface) FillRect(r Rect, v byte) {
	r = r.Clamp(s.W, s.H)
	if r.Empty() {
		return
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		off := y*s.W + r.X
		for i := 0; i < r.W; i++ {
			s.px[off+i] = v
		}
	}
}

// Frame draws a 1px-thick (or thicker) rectangle outline.
func (s *Surface) Frame(r Rect, t int, v byte) {
	if r.Empty() || t <= 0 {
		return
	}
	s.FillRect(Rect{r.X, r.Y, r.W, t}, v)
	s.FillRect(Rect{r.X, r.Y + r.H - t, r.W, t}, v)
	s.FillRect(Rect{r.X, r.Y, t, r.H}, v)
	s.FillRect(Rect{r.X + r.W - t, r.Y, t, r.H}, v)
}

// Stamp paints a filled disc. It is the only primitive strokes are built from,
// so the dirty rectangle is always exactly the disc's bounding box.
func (s *Surface) Stamp(cx, cy int, radius float64, v byte, dirty *Rect) {
	if radius < 0.5 {
		radius = 0.5
	}
	rr := int(math.Ceil(radius))
	rad2 := radius * radius
	top := s.ClipTop
	for y := cy - rr; y <= cy+rr; y++ {
		if y < top || y >= s.H {
			continue
		}
		dy := float64(y - cy)
		row := y * s.W
		for x := cx - rr; x <= cx+rr; x++ {
			if x < 0 || x >= s.W {
				continue
			}
			dx := float64(x - cx)
			if dx*dx+dy*dy <= rad2 {
				s.px[row+x] = v
			}
		}
	}
	if dirty != nil {
		// Clip the reported box too, otherwise a stroke near the toolbar would
		// schedule a refresh of toolbar rows that never changed.
		box := Rect{cx - rr, cy - rr, 2*rr + 1, 2*rr + 1}
		if box.Y < top {
			box.H -= top - box.Y
			box.Y = top
		}
		dirty.Add(box)
	}
}

// Stroke paints a round-capped line by stamping discs along it. The step is
// radius/2 so consecutive discs always overlap -- no gaps at speed, and the
// cost stays bounded for long segments.
func (s *Surface) Stroke(x0, y0, x1, y1 int, radius float64, v byte, dirty *Rect) {
	dx, dy := float64(x1-x0), float64(y1-y0)
	dist := math.Hypot(dx, dy)
	if dist < 0.5 {
		s.Stamp(x0, y0, radius, v, dirty)
		return
	}
	step := math.Max(1, radius/2)
	steps := int(math.Ceil(dist / step))
	if steps < 1 {
		steps = 1
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		s.Stamp(x0+int(math.Round(dx*t)), y0+int(math.Round(dy*t)), radius, v, dirty)
	}
}

// BlitTo copies region r into a strided destination buffer (the framebuffer).
func (s *Surface) BlitTo(dst []byte, stride int, r Rect) {
	r = r.Clamp(s.W, s.H)
	if r.Empty() {
		return
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		dstOff := y*stride + r.X
		srcOff := y*s.W + r.X
		copy(dst[dstOff:dstOff+r.W], s.px[srcOff:srcOff+r.W])
	}
}

// DiffAgainst returns the bounding box of every pixel where s differs from a
// strided buffer. Used by the watchdog to notice the framework painting over us.
func (s *Surface) DiffAgainst(other []byte, stride int) Rect {
	var diff Rect
	for y := 0; y < s.H; y++ {
		row := other[y*stride : y*stride+s.W]
		want := s.px[y*s.W : (y+1)*s.W]
		for x := 0; x < s.W; x++ {
			if row[x] != want[x] {
				diff.Add(Rect{x, y, 1, 1})
			}
		}
	}
	return diff
}
