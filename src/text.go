package main

// DrawGlyph paints a pre-rendered glyph with its pen on the baseline.
func (s *Surface) DrawGlyph(g glyph, penX, baseY int, v byte) {
	x0 := penX + g.ox
	y0 := baseY + g.oy
	for y := 0; y < g.h; y++ {
		yy := y0 + y
		if yy < 0 || yy >= s.H {
			continue
		}
		row := yy * s.W
		for x := 0; x < g.w; x++ {
			if g.bits[y*g.w+x] == 0 {
				continue
			}
			xx := x0 + x
			if xx < 0 || xx >= s.W {
				continue
			}
			s.px[row+xx] = v
		}
	}
}

// TextWidth measures an ASCII string in pixels.
func TextWidth(str string) int {
	w := 0
	for _, r := range str {
		if r < 32 || r > 126 {
			continue
		}
		w += asciiGlyphs[r-32].adv
	}
	return w
}

// DrawText paints ASCII text and returns the advance.
func (s *Surface) DrawText(x, baseY int, str string, v byte) int {
	pen := x
	for _, r := range str {
		if r < 32 || r > 126 {
			continue
		}
		g := asciiGlyphs[r-32]
		s.DrawGlyph(g, pen, baseY, v)
		pen += g.adv
	}
	return pen - x
}

// LabelWidth measures a pre-rendered CJK label.
func LabelWidth(label string) int {
	if g, ok := labelGlyphs[label]; ok {
		return g.adv
	}
	return 0
}

// DrawLabel paints a pre-rendered CJK label and returns its advance.
func (s *Surface) DrawLabel(x, baseY int, label string, v byte) int {
	g, ok := labelGlyphs[label]
	if !ok {
		return 0
	}
	s.DrawGlyph(g, x, baseY, v)
	return g.adv
}
