package main

import "fmt"

// CalcUI is the whole on-screen layout of the calculator: a title bar with a
// close button, a single result display, and a 4x5 keypad. Every button's
// hit rectangle is exactly the rectangle that is drawn (half-open), so what
// the finger sees is what it taps.
type CalcUI struct {
	W, H int

	TitleH      int
	DisplayRect Rect
	Keys        []Key
	HamburgerKey Key

	// CloseKey is also in Keys; kept separately for callers that want it.
	CloseKey Key

	// Settings menu geometry. It overlays the calculator while open; its
	// rectangle is the only region refreshed on open/close.
	MenuRect          Rect
	MenuKeys          []Key
	MenuBrightnessRow Rect
	MenuBacklightRow  Rect
}

type KeyKind int

const (
	KeyDigit KeyKind = iota
	KeyOp
	KeyEquals
	KeyClear
	KeyBackspace
	KeyClose
	KeyMenu
	KeyMenuClose
	KeyBrightnessUp
	KeyBrightnessDown
	KeyBacklightToggle
)

type Key struct {
	Kind  KeyKind
	Digit byte
	Op    CalcOp
	Label string
	Scale int
	Rect  Rect
}

const (
	uiMargin     = 24
	uiTitleH     = 104
	uiDisplayTop = 124
	uiDisplayH   = 296
	uiKeypadTop  = 440
	uiGap        = 12
	uiInk        = 0x00
	uiPaper      = 0xFF
)

func NewCalcUI(w, h int) *CalcUI {
	ui := &CalcUI{W: w, H: h, TitleH: uiTitleH}
	ui.DisplayRect = Rect{uiMargin, uiDisplayTop, w - 2*uiMargin, uiDisplayH}

	// Close button, top right. It used to be a 96px box with a scale-3 X,
	// much heavier than the other glyphs; 72px with a scale-2 X is closer to
	// the keypad labels and leaves the title band visually balanced.
	closeSize := 72
	ui.CloseKey = Key{
		Kind: KeyClose, Label: "X", Scale: 2,
		Rect: Rect{w - uiMargin - closeSize, (uiTitleH - closeSize) / 2, closeSize, closeSize},
	}
	// Hamburger button, top left. It lives entirely in the title band
	// (y 4..96) so it never overlaps the display (y >= 124) or keypad (y >= 440).
	ui.HamburgerKey = Key{
		Kind: KeyMenu, Label: "MENU", Scale: 2,
		Rect: Rect{uiMargin, 4, uiTitleH - 12, uiTitleH - 12},
	}
	ui.Keys = append(ui.Keys, ui.CloseKey)
	ui.Keys = append(ui.Keys, ui.HamburgerKey)

	cols, rows := 4, 5
	availW := w - 2*uiMargin
	availH := h - uiKeypadTop - uiMargin
	colW := (availW - (cols-1)*uiGap) / cols
	rowH := (availH - (rows-1)*uiGap) / rows

	cell := func(c, r, cspan int) Rect {
		return Rect{
			X: uiMargin + c*(colW+uiGap),
			Y: uiKeypadTop + r*(rowH+uiGap),
			W: colW*cspan + uiGap*(cspan-1),
			H: rowH,
		}
	}
	add := func(k Key) { ui.Keys = append(ui.Keys, k) }
	digit := func(d byte, c, r int) {
		add(Key{Kind: KeyDigit, Digit: d, Label: string(d), Scale: 3, Rect: cell(c, r, 1)})
	}
	op := func(o CalcOp, c, r int) {
		// Operator glyphs have sparser ink than digits, so they are drawn one
		// step larger to stay legible on the e-ink panel.
		add(Key{Kind: KeyOp, Op: o, Label: o.String(), Scale: 4, Rect: cell(c, r, 1)})
	}

	// 7 8 9 /     4 5 6 *     1 2 3 -     C 0 . +
	digit('7', 0, 0)
	digit('8', 1, 0)
	digit('9', 2, 0)
	op(opDiv, 3, 0)

	digit('4', 0, 1)
	digit('5', 1, 1)
	digit('6', 2, 1)
	op(opMul, 3, 1)

	digit('1', 0, 2)
	digit('2', 1, 2)
	digit('3', 2, 2)
	op(opSub, 3, 2)

	add(Key{Kind: KeyClear, Label: "C", Scale: 3, Rect: cell(0, 3, 1)})
	digit('0', 1, 3)
	add(Key{Kind: KeyDigit, Digit: '.', Label: ".", Scale: 3, Rect: cell(2, 3, 1)})
	op(opAdd, 3, 3)

	// Bottom row: a wide backspace and a wide equals.
	add(Key{Kind: KeyBackspace, Label: "<-", Scale: 3, Rect: cell(0, 4, 2)})
	add(Key{Kind: KeyEquals, Label: "=", Scale: 5, Rect: cell(2, 4, 2)})

	// ---- settings menu (built last, not in ui.Keys: it has its own hit test) ----
	mw, mh := 720, 560
	m := Rect{(w - mw) / 2, 240, mw, mh}
	ui.MenuRect = m
	ui.MenuBrightnessRow = Rect{m.X + 20, m.Y + 130, m.W - 40, 190}
	ui.MenuBacklightRow = Rect{m.X + 20, m.Y + 350, m.W - 40, 170}
	ui.MenuKeys = []Key{
		{Kind: KeyMenuClose, Label: "X", Scale: 3, Rect: Rect{m.X + m.W - 92, m.Y + 12, 76, 76}},
		{Kind: KeyBrightnessDown, Label: "-", Scale: 3, Rect: Rect{m.X + 40, ui.MenuBrightnessRow.Y + 86, 180, 80}},
		{Kind: KeyBrightnessUp, Label: "+", Scale: 3, Rect: Rect{m.X + 240, ui.MenuBrightnessRow.Y + 86, 180, 80}},
		{Kind: KeyBacklightToggle, Label: "TOGGLE", Scale: 2, Rect: Rect{m.X + 300, ui.MenuBacklightRow.Y + 86, 260, 70}},
	}

	return ui
}

// Hit returns the key whose drawn rectangle contains (x, y). Rectangles are
// half-open, matching the drawn outlines.
func (ui *CalcUI) Hit(x, y int) (Key, bool) {
	for _, k := range ui.Keys {
		if k.Rect.Contains(x, y) {
			return k, true
		}
	}
	return Key{}, false
}

// MenuHit is the hit test used while the settings menu is open. Calculator
// keys are intentionally not reachable then.
func (ui *CalcUI) MenuHit(x, y int) (Key, bool) {
	for _, k := range ui.MenuKeys {
		if k.Rect.Contains(x, y) {
			return k, true
		}
	}
	return Key{}, false
}

// KeyForDigit / KeyForOp are used by the scripted demo to locate a button.
func (ui *CalcUI) KeyForDigit(d byte) (Key, bool) {
	for _, k := range ui.Keys {
		if k.Kind == KeyDigit && k.Digit == d {
			return k, true
		}
	}
	return Key{}, false
}

func (ui *CalcUI) KeyForOp(o CalcOp) (Key, bool) {
	for _, k := range ui.Keys {
		if k.Kind == KeyOp && k.Op == o {
			return k, true
		}
	}
	return Key{}, false
}

func (ui *CalcUI) KeyForKind(kind KeyKind) (Key, bool) {
	for _, k := range ui.Keys {
		if k.Kind == kind {
			return k, true
		}
	}
	return Key{}, false
}

// wrapText breaks a string into lines that fit maxWidth at the given scale.
// The calculator font is effectively monospaced for digits and operators, so
// greedy character wrapping keeps every key visible in input order.
func wrapText(str string, maxWidth, scale int) []string {
	if str == "" {
		return []string{""}
	}
	var lines []string
	cur := ""
	for _, r := range str {
		cand := cur + string(r)
		if TextWidthScaled(cand, scale) > maxWidth && cur != "" {
			lines = append(lines, cur)
			cur = string(r)
		} else {
			cur = cand
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// layoutExpression picks the largest integer scale that fits the whole
// expression in the available height, wrapping as needed. It never truncates:
// even a long expression stays completely visible.
func layoutExpression(expr string, width, height int) (lines []string, scale int) {
	for scale = 3; scale >= 1; scale-- {
		lines = wrapText(expr, width, scale)
		lineH := 26*scale + 8
		if len(lines)*lineH <= height {
			return lines, scale
		}
	}
	// scale == 1 already fits any expression the engine can hold (<= 200
	// characters); return it as the safe fallback.
	return lines, 1
}

// Draw paints the complete calculator onto the backing surface. Everything is
// pure black on white: greys and anti-aliasing are avoided because the du
// waveform used for key presses only resolves two levels reliably.
func (ui *CalcUI) Draw(s *Surface, c *Calculator) {
	s.FillRect(Rect{0, 0, ui.W, ui.H}, uiPaper)

	// Title bar, separated from the body by a hairline.
	s.FillRect(Rect{0, uiTitleH - 2, ui.W, 2}, uiInk)
	drawHamburger(s, ui.HamburgerKey, uiInk)
	s.DrawTextScaled(ui.HamburgerKey.Rect.X+ui.HamburgerKey.Rect.W+16, 66, "CALCULATOR", 2, uiInk)
	drawClose(s, ui.CloseKey, uiInk)

	// Result display with a heavier frame.
	d := ui.DisplayRect
	s.Frame(d, 4, uiInk)

	expr := c.Expr
	if expr == "" && !c.ShowResult {
		expr = "0" // idle placeholder; not part of the expression
	}
	innerW := d.W - 28
	areaTop := d.Y + 12
	areaBottom := d.Y + d.H - 12
	if c.ShowResult {
		// Leave room below for the hairline and the result line.
		areaBottom = d.Y + d.H - 124
	}
	lines, scale := layoutExpression(expr, innerW, areaBottom-areaTop)
	y := areaTop + 20*scale
	for _, line := range lines {
		s.DrawTextScaled(d.X+14, y, line, scale, uiInk)
		y += 26*scale + 8
	}

	if c.ShowResult {
		sep := d.Y + d.H - 116
		s.FillRect(Rect{d.X + 14, sep, d.W - 28, 2}, uiInk)
		result := c.Display
		rs := 4
		if TextWidthScaled(result, rs) > innerW && rs > 2 {
			rs--
		}
		tw := TextWidthScaled(result, rs)
		x := d.X + d.W - 14 - tw
		if x < d.X+14 {
			x = d.X + 14
		}
		s.DrawTextScaled(x, d.Y+d.H-28, result, rs, uiInk)
	}

	for _, k := range ui.Keys {
		if k.Kind == KeyClose || k.Kind == KeyMenu {
			continue // close and hamburger are drawn explicitly above
		}
		drawKey(s, k)
	}
}

// drawKey draws a hollow outlined button with a centered label. Hollow buttons
// were chosen over filled ones after the draw app found that solid black blocks
// look poor on this panel.
func drawKey(s *Surface, k Key) {
	r := k.Rect
	s.Frame(r, 4, uiInk)
	tw := TextWidthScaled(k.Label, k.Scale)
	x := r.X + (r.W-tw)/2
	// A 26px glyph sits about 20px above its baseline; centre the glyph box.
	baseY := r.Y + r.H/2 + (20-7)*k.Scale/2
	s.DrawTextScaled(x, baseY, k.Label, k.Scale, uiInk)
}

// drawHamburger paints the "三" glyph as three evenly spaced bars inside a
// hollow button. It is drawn with primitives rather than a font because the
// compact ASCII glyph set has no CJK characters.
func drawHamburger(s *Surface, k Key, v byte) {
	r := k.Rect
	s.Frame(r, 4, v)
	barW := r.W - 32
	for i := 0; i < 3; i++ {
		y := r.Y + 24 + i*20
		s.FillRect(Rect{r.X + 16, y, barW, 6}, v)
	}
}

// drawClose paints a clean X from two solid diagonal strokes instead of the
// font's thin, spindly glyph. Same hollow frame as the other buttons.
func drawClose(s *Surface, k Key, v byte) {
	r := k.Rect
	s.Frame(r, 4, v)
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	half := r.W/2 - 16
	for i := -half; i <= half; i++ {
		s.FillRect(Rect{cx + i - 2, cy + i - 2, 5, 5}, v)
		s.FillRect(Rect{cx + i - 2, cy - i - 2, 5, 5}, v)
	}
}

// DrawMenu paints the settings overlay. It touches only MenuRect, which is
// what lets the app refresh just that panel on open/close.
func (ui *CalcUI) DrawMenu(s *Surface, st *Settings) {
	m := ui.MenuRect
	s.FillRect(m, uiPaper)
	s.Frame(m, 4, uiInk)
	s.DrawTextScaled(m.X+24, m.Y+52, "SETTINGS", 2, uiInk)

	br, lr := ui.MenuBrightnessRow, ui.MenuBacklightRow
	s.Frame(br, 3, uiInk)
	s.Frame(lr, 3, uiInk)
	s.DrawTextScaled(m.X+40, br.Y+50, "BRIGHTNESS", 2, uiInk)
	s.DrawTextScaled(m.X+480, br.Y+50, fmt.Sprintf("%d/%d", st.Brightness, maxBrightness), 3, uiInk)
	s.DrawTextScaled(m.X+40, lr.Y+50, "BACKLIGHT", 2, uiInk)
	status := "OFF"
	if st.Backlight {
		status = "ON"
	}
	s.DrawTextScaled(m.X+440, lr.Y+50, status, 3, uiInk)

	for _, k := range ui.MenuKeys {
		if k.Kind == KeyMenuClose {
			drawClose(s, k, uiInk)
		} else {
			drawKey(s, k)
		}
	}
}
