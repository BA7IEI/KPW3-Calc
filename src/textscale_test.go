package main

import (
	"math"
	"testing"
)

func inkCount(g glyph) int {
	n := 0
	for _, b := range g.bits {
		if b != 0 {
			n++
		}
	}
	return n
}

// inkBounds returns the bounding box of a glyph's inked pixels within its box.
func inkBounds(g glyph) (x0, y0, x1, y1 int) {
	x0, y0 = g.w, g.h
	x1, y1 = -1, -1
	for y := 0; y < g.h; y++ {
		for x := 0; x < g.w; x++ {
			if g.bits[y*g.w+x] != 0 {
				if x < x0 {
					x0 = x
				}
				if y < y0 {
					y0 = y
				}
				if x > x1 {
					x1 = x
				}
				if y > y1 {
					y1 = y
				}
			}
		}
	}
	return
}

func TestOperatorGlyphsKeepTheirBearing(t *testing.T) {
	for _, r := range []rune{'*', '='} {
		g, ok := scaledGlyph(r)
		if !ok {
			t.Fatalf("missing glyph %c", r)
		}
		x0, _, x1, _ := inkBounds(g)
		if g.w > g.adv {
			t.Errorf("%c: width %d exceeds advance %d", r, g.w, g.adv)
		}
		if x0 < 2 || g.adv-x1 < 2 {
			t.Errorf("%c: ink [%d..%d] too close to neighbours in advance %d", r, x0, x1, g.adv)
		}
	}
}

func TestOperatorGlyphsMatchDigitScale(t *testing.T) {
	digit := asciiGlyphs['0'-32]
	_, dy0, _, dy1 := inkBounds(digit)
	digitCenter := float64(dy0+dy1) / 2
	mul, ok := scaledGlyph('*')
	if !ok {
		t.Fatal("missing '*' glyph")
	}
	eq, ok := scaledGlyph('=')
	if !ok {
		t.Fatal("missing '=' glyph")
	}
	// Operators should be close to a digit's box, not twice as wide, and
	// still carry enough ink to stay legible on e-ink.
	for name, g := range map[string]glyph{"*": mul, "=": eq} {
		if g.w > digit.w+2 || g.w < digit.w-2 {
			t.Errorf("%c width %d is out of proportion with digit width %d", name[0], g.w, digit.w)
		}
		if inkCount(g) < 28 {
			t.Errorf("%c has too little ink: %d", name[0], inkCount(g))
		}
		_, y0, x1, y1 := inkBounds(g)
		if x1 >= g.adv {
			t.Errorf("%c ink overflows its advance", name[0])
		}
		center := float64(y0+y1) / 2
		if math.Abs(center-digitCenter) > 1.5 {
			t.Errorf("%c ink centred at %.1f, digits at %.1f", name[0], center, digitCenter)
		}
		if y1-y0 > 12 {
			t.Errorf("%c is too tall for a centred operator: %dpx", name[0], y1-y0)
		}
	}
	// Both must still be much clearer than the generated 8px/14px glyphs.
	if old := asciiGlyphs['*'-32]; inkCount(old) >= inkCount(mul) {
		t.Errorf("custom '*' should have more ink than the font's %dpx glyph", old.w)
	}
	if old := asciiGlyphs['='-32]; inkCount(old) >= inkCount(eq) {
		t.Errorf("custom '=' should have more ink than the font's %dpx glyph", old.w)
	}
}

func TestOperatorGlyphsRenderInExpressions(t *testing.T) {
	s := NewSurface(400, 120)
	w := s.DrawTextScaled(10, 60, "9*2=", 3, 0x00)
	if w <= 0 {
		t.Fatalf("expression did not advance")
	}
	inked := 0
	for _, v := range s.px {
		if v == 0x00 {
			inked++
		}
	}
	if inked < 300 {
		t.Errorf("expression rendered too little ink: %d", inked)
	}
	if got := TextWidthScaled("9*2=", 3); got != w {
		t.Errorf("measure %d differs from rendered advance %d", got, w)
	}
}
