package main

// The generated ASCII font renders '*' in an 8px box and '=' in a 14px box.
// At integer scaling those two operators stay microscopic compared with the
// digits, so they are replaced with custom glyphs that fill the 26px em box:
// '*' becomes a bold multiplication cross and '=' two solid bars.
func makeOperatorGlyphs() map[rune]glyph {
	set := func(g *glyph, x, y int) {
		if x >= 0 && x < g.w && y >= 0 && y < g.h {
			g.bits[y*g.w+x] = 1
		}
	}

	// Both glyphs use adv == w with a small blank bearing on each side. The
	// ink is close to the width of a digit (the font's digits are 14px boxes
	// with about 12px of ink), so operators no longer dominate an expression.
	// Digits ink y=6..19, centred at 12.5. Both operators are drawn small
	// around that same line: a compact centred multiplication sign and two
	// short bars for '=', instead of full-height strokes.
	eq := glyph{adv: 13, w: 13, h: 26, ox: 0, oy: -20, bits: make([]byte, 13*26)}
	for y := 9; y < 12; y++ {
		for x := 2; x < 11; x++ {
			set(&eq, x, y)
		}
	}
	for y := 14; y < 17; y++ {
		for x := 2; x < 11; x++ {
			set(&eq, x, y)
		}
	}

	mul := glyph{adv: 13, w: 13, h: 26, ox: 0, oy: -20, bits: make([]byte, 13*26)}
	for i := 0; i <= 7; i++ {
		y := 8 + i
		x1 := 3 + i
		x2 := 10 - i
		for d := 0; d <= 1; d++ {
			set(&mul, x1+d, y)
			set(&mul, x2+d, y)
		}
	}

	return map[rune]glyph{'*': mul, '=': eq}
}

var operatorGlyphs = makeOperatorGlyphs()

// scaledGlyph returns the glyph to use for a rune at any scale.
func scaledGlyph(r rune) (glyph, bool) {
	if g, ok := operatorGlyphs[r]; ok {
		return g, true
	}
	if r >= 32 && r <= 126 {
		return asciiGlyphs[r-32], true
	}
	return glyph{}, false
}

// DrawTextScaled paints ASCII text with every font pixel expanded to a
// scale×scale block. The base font is a compact 26-pixel glyph set, which is
// too small to read at arm's length on a 1072-pixel panel; integer scaling
// keeps the strokes crisp (no interpolation) on a 1-bit e-ink display.
//
// x is the pen position and baseY is the baseline, matching DrawText.
func (s *Surface) DrawTextScaled(x, baseY int, str string, scale int, v byte) int {
	if scale < 1 {
		scale = 1
	}
	pen := x
	for _, r := range str {
		g, ok := scaledGlyph(r)
		if !ok {
			continue
		}
		x0 := pen + g.ox*scale
		y0 := baseY + g.oy*scale
		for gy := 0; gy < g.h; gy++ {
			yy := y0 + gy*scale
			if yy < 0 || yy >= s.H {
				continue
			}
			for gx := 0; gx < g.w; gx++ {
				if g.bits[gy*g.w+gx] == 0 {
					continue
				}
				xx := x0 + gx*scale
				for sy := 0; sy < scale; sy++ {
					y := yy + sy
					if y < 0 || y >= s.H {
						continue
					}
					row := y * s.W
					for sx := 0; sx < scale; sx++ {
						px := xx + sx
						if px >= 0 && px < s.W {
							s.px[row+px] = v
						}
					}
				}
			}
		}
		pen += g.adv * scale
	}
	return pen - x
}

// TextWidthScaled measures ASCII text at the given integer scale.
func TextWidthScaled(str string, scale int) int {
	if scale < 1 {
		scale = 1
	}
	w := 0
	for _, r := range str {
		g, ok := scaledGlyph(r)
		if !ok {
			continue
		}
		w += g.adv * scale
	}
	return w
}

// textHeightScaled is the nominal glyph box height at a given scale, useful
// for centering a label inside a button.
func textHeightScaled(scale int) int {
	if scale < 1 {
		scale = 1
	}
	return 26 * scale
}
