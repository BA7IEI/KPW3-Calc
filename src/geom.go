package main

// Rect is a pixel rectangle in screen coordinates.
type Rect struct{ X, Y, W, H int }

func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

func (r Rect) Area() int {
	if r.Empty() {
		return 0
	}
	return r.W * r.H
}

func (r Rect) Contains(x, y int) bool {
	return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H
}

// Add grows r to also cover o.
func (r *Rect) Add(o Rect) {
	if o.Empty() {
		return
	}
	if r.Empty() {
		*r = o
		return
	}
	x0, y0 := r.X, r.Y
	if o.X < x0 {
		x0 = o.X
	}
	if o.Y < y0 {
		y0 = o.Y
	}
	x1, y1 := r.X+r.W, r.Y+r.H
	if o.X+o.W > x1 {
		x1 = o.X + o.W
	}
	if o.Y+o.H > y1 {
		y1 = o.Y + o.H
	}
	*r = Rect{x0, y0, x1 - x0, y1 - y0}
}

// Clamp trims r to the w x h screen.
func (r Rect) Clamp(w, h int) Rect {
	x0, y0 := r.X, r.Y
	x1, y1 := r.X+r.W, r.Y+r.H
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > w {
		x1 = w
	}
	if y1 > h {
		y1 = h
	}
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

// Align expands r outwards to multiples of n. The EPDC is happiest with
// aligned update regions, and rounding outwards never loses dirty pixels.
func (r Rect) Align(n, w, h int) Rect {
	if r.Empty() {
		return r
	}
	x0 := (r.X / n) * n
	y0 := (r.Y / n) * n
	x1 := ((r.X + r.W + n - 1) / n) * n
	y1 := ((r.Y + r.H + n - 1) / n) * n
	return Rect{x0, y0, x1 - x0, y1 - y0}.Clamp(w, h)
}

// ContainsRect reports whether r fully covers o.
func (r Rect) ContainsRect(o Rect) bool {
	if o.Empty() {
		return true
	}
	if r.Empty() {
		return false
	}
	return o.X >= r.X && o.Y >= r.Y &&
		o.X+o.W <= r.X+r.W && o.Y+o.H <= r.Y+r.H
}
