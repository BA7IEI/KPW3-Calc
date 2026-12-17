package main

import "testing"

func TestKeyLayoutBoundsAndOverlap(t *testing.T) {
	for _, size := range [][2]int{{1072, 1448}, {800, 1200}} {
		w, h := size[0], size[1]
		ui := NewCalcUI(w, h)
		// close + hamburger + 10 digits + '.' + 4 operators + clear + backspace + equals
		if len(ui.Keys) != 20 {
			t.Errorf("%dx%d: got %d keys, want 20", w, h, len(ui.Keys))
		}
		for i, k := range ui.Keys {
			r := k.Rect
			if r.X < 0 || r.Y < 0 || r.X+r.W > w || r.Y+r.H > h {
				t.Errorf("%dx%d key %d (%s) out of bounds: %v", w, h, i, k.Label, r)
			}
			if r.W < 40 || r.H < 40 {
				t.Errorf("%dx%d key %d (%s) too small for a finger: %v", w, h, i, k.Label, r)
			}
			for j := i + 1; j < len(ui.Keys); j++ {
				o := ui.Keys[j].Rect
				overlap := r.X < o.X+o.W && o.X < r.X+r.W && r.Y < o.Y+o.H && o.Y < r.Y+r.H
				if overlap {
					t.Errorf("%dx%d keys %d (%s) and %d (%s) overlap: %v / %v",
						w, h, i, k.Label, j, ui.Keys[j].Label, r, o)
				}
			}
		}
	}
}

func TestHitAtKeyCenters(t *testing.T) {
	ui := NewCalcUI(1072, 1448)
	for i, k := range ui.Keys {
		cx, cy := k.Rect.X+k.Rect.W/2, k.Rect.Y+k.Rect.H/2
		got, ok := ui.Hit(cx, cy)
		if !ok || got.Label != k.Label || got.Kind != k.Kind {
			t.Errorf("key %d (%s) center hit => (%v, %v), want that key", i, k.Label, got.Label, ok)
		}
	}

	// The display and the gaps must not be tappable keys.
	for _, p := range [][2]int{{10, 10}, {500, 300}, {ui.DisplayRect.X + 5, ui.DisplayRect.Y + 5}} {
		if k, ok := ui.Hit(p[0], p[1]); ok {
			t.Errorf("point %v hit key %s, want no key", p, k.Label)
		}
	}
}

func TestKeyCoverage(t *testing.T) {
	ui := NewCalcUI(1072, 1448)
	digits := map[byte]bool{}
	ops := map[CalcOp]bool{}
	kinds := map[KeyKind]int{}
	for _, k := range ui.Keys {
		kinds[k.Kind]++
		if k.Kind == KeyDigit {
			digits[k.Digit] = true
		}
		if k.Kind == KeyOp {
			ops[k.Op] = true
		}
	}
	for _, d := range []byte{'0', '1', '2', '3', '4', '5', '6', '7', '8', '9', '.'} {
		if !digits[d] {
			t.Errorf("missing digit key %c", d)
		}
	}
	for _, o := range []CalcOp{opAdd, opSub, opMul, opDiv} {
		if !ops[o] {
			t.Errorf("missing operator key %c", o)
		}
	}
	for _, kind := range []KeyKind{KeyEquals, KeyClear, KeyBackspace, KeyClose, KeyMenu} {
		if kinds[kind] != 1 {
			t.Errorf("key kind %d: got %d buttons, want 1", kind, kinds[kind])
		}
	}
}

func TestCloseButtonIsProportional(t *testing.T) {
	ui := NewCalcUI(1072, 1448)
	r := ui.CloseKey.Rect
	if r.W > 80 || r.H > 80 {
		t.Errorf("close button too large: %v", r)
	}
	if ui.CloseKey.Scale > 2 {
		t.Errorf("close glyph scale %d too large", ui.CloseKey.Scale)
	}
	if r.Y < 0 || r.Y+r.H > ui.TitleH {
		t.Errorf("close button leaves the title band: %v", r)
	}
	if r.Y+r.H >= ui.DisplayRect.Y {
		t.Errorf("close button overlaps the display area: %v", r)
	}
	if r.X <= ui.HamburgerKey.Rect.X+ui.HamburgerKey.Rect.W {
		t.Errorf("close button overlaps the hamburger: %v", r)
	}
}

func TestCloseButtonInkShape(t *testing.T) {
	ui := NewCalcUI(1072, 1448)
	s := NewSurface(ui.W, ui.H)
	ui.Draw(s, NewCalculator())

	r := ui.CloseKey.Rect
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	ink := 0
	for y := r.Y + 8; y < r.Y+r.H-8; y++ {
		for x := r.X + 8; x < r.X+r.W-8; x++ {
			if s.px[y*s.W+x] == 0x00 {
				ink++
			}
		}
	}
	if ink < 500 || ink > 3000 {
		t.Errorf("close X ink %d outside expected range", ink)
	}
	// Both diagonals must be present in all four quadrants.
	for _, p := range [][2]int{{cx - 16, cy - 16}, {cx + 16, cy - 16}, {cx - 16, cy + 16}, {cx + 16, cy + 16}} {
		found := false
		for dy := -3; dy <= 3 && !found; dy++ {
			for dx := -3; dx <= 3 && !found; dx++ {
				if s.px[(p[1]+dy)*s.W+p[0]+dx] == 0x00 {
					found = true
				}
			}
		}
		if !found {
			t.Errorf("close X missing ink near %v", p)
		}
	}
}

func TestResultFitsDisplay(t *testing.T) {
	ui := NewCalcUI(1072, 1448)
	for _, s := range []string{"0", "4.5", "12345678901234", "1.00000e+12", "Error", "-99999999999999"} {
		if w := TextWidthScaled(s, 4); w > ui.DisplayRect.W-28 {
			t.Errorf("%q at scale 4 is %dpx wide, display inner width is %d", s, w, ui.DisplayRect.W-28)
		}
	}
}

func TestWrapTextKeepsEveryCharacter(t *testing.T) {
	for _, expr := range []string{
		"12+7=",
		"1234567890*9876543210/12345=",
		"0.1+0.2+0.3+0.4+0.5+0.6+0.7+0.8+0.9=",
	} {
		for _, scale := range []int{1, 2, 3} {
			lines := wrapText(expr, 300, scale)
			var joined string
			for _, l := range lines {
				joined += l
			}
			if joined != expr {
				t.Errorf("scale %d: wrapped %q into %v, joined=%q", scale, expr, lines, joined)
			}
			for _, l := range lines {
				if TextWidthScaled(l, scale) > 300 {
					t.Errorf("scale %d: line %q is wider than 300px", scale, l)
				}
			}
		}
	}
}

func TestLongExpressionAlwaysFits(t *testing.T) {
	ui := NewCalcUI(1072, 1448)
	innerW := ui.DisplayRect.W - 28
	fullHeight := ui.DisplayRect.H - 24
	resultHeight := ui.DisplayRect.H - 136

	exprs := []string{
		"12+7=",
		"1+2+3+4+5+6+7+8+9+10+11+12+13+14+15=",
	}
	long := ""
	for i := 0; i < 200; i++ {
		long += string(byte('0'+i%10))
	}
	exprs = append(exprs, long)

	for _, expr := range exprs {
		for _, height := range []int{fullHeight, resultHeight} {
			lines, scale := layoutExpression(expr, innerW, height)
			if scale < 1 || scale > 3 {
				t.Errorf("scale %d out of range", scale)
			}
			joined := ""
			for _, l := range lines {
				joined += l
			}
			if joined != expr {
				t.Errorf("expression was truncated: got %d chars, want %d", len(joined), len(expr))
			}
			if used := len(lines) * (26*scale + 8); used > height {
				t.Errorf("expression uses %dpx in %dpx at scale %d", used, height, scale)
			}
		}
	}
}
