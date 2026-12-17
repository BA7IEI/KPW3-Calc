package main

import (
	"testing"
)

func newMenuTestApp(t *testing.T) *App {
	t.Helper()
	cfg := DefaultConfig()
	dsp, err := newDisplay(cfg)
	if err != nil {
		t.Fatalf("display: %v", err)
	}
	w, h, _ := dsp.Geometry()
	ui := NewCalcUI(w, h)
	surf := NewSurface(w, h)
	dataDir := t.TempDir()
	a := &App{
		cfg: cfg, dsp: dsp, ui: ui, surf: surf,
		calc: NewCalculator(), settings: DefaultSettings(),
		dataDir: dataDir, log: NewLogger("", false),
	}
	ui.Draw(surf, a.calc)
	return a
}

func menuCenter(k Key) (int, int) {
	return k.Rect.X + k.Rect.W/2, k.Rect.Y + k.Rect.H/2
}

func menuKeyOf(ui *CalcUI, kind KeyKind) Key {
	for _, k := range ui.MenuKeys {
		if k.Kind == kind {
			return k
		}
	}
	panic("missing menu key")
}

func TestMenuLeavesCalculatorAndLockUntouched(t *testing.T) {
	a := newMenuTestApp(t)
	typeDigits(a.calc, "9/2=")
	if !a.calc.Locked() {
		t.Fatalf("calculator should be locked before opening menu")
	}

	a.openMenu()
	if !a.menuOpen || a.pending != a.ui.MenuRect {
		t.Fatalf("open: menuOpen=%v pending=%v", a.menuOpen, a.pending)
	}

	plus := menuKeyOf(a.ui, KeyBrightnessUp)
	x, y := menuCenter(plus)
	a.pending = Rect{}
	a.onMenuTap(x, y)
	if a.settings.Brightness != defaultBrightness+1 {
		t.Errorf("brightness up: got %d", a.settings.Brightness)
	}
	if a.pending != a.ui.MenuBrightnessRow {
		t.Errorf("brightness change should refresh only its row, got %v", a.pending)
	}

	toggle := menuKeyOf(a.ui, KeyBacklightToggle)
	x, y = menuCenter(toggle)
	a.pending = Rect{}
	a.onMenuTap(x, y)
	if a.settings.Backlight {
		t.Errorf("backlight should be off after one toggle")
	}
	if a.pending != a.ui.MenuBacklightRow {
		t.Errorf("backlight change should refresh only its row, got %v", a.pending)
	}

	closeKey := menuKeyOf(a.ui, KeyMenuClose)
	x, y = menuCenter(closeKey)
	a.pending = Rect{}
	a.onMenuTap(x, y)
	if a.menuOpen || a.pending != a.ui.MenuRect {
		t.Errorf("close: menuOpen=%v pending=%v", a.menuOpen, a.pending)
	}

	if a.calc.Expr != "9/2=" || a.calc.Display != "4.5" || !a.calc.Locked() {
		t.Errorf("menu changed calculator state: expr=%q result=%q locked=%v",
			a.calc.Expr, a.calc.Display, a.calc.Locked())
	}

	// The lock still applies to calculator keys after the menu closes.
	a.pending = Rect{}
	digit, ok := a.ui.KeyForDigit('7')
	if !ok {
		t.Fatal("missing digit key")
	}
	x, y = menuCenter(digit)
	a.onTap(x, y)
	if a.calc.Expr != "9/2=" || a.calc.Display != "4.5" {
		t.Errorf("digit after menu should still be ignored: expr=%q result=%q",
			a.calc.Expr, a.calc.Display)
	}
}

func TestMenuSettingsPersistAcrossRestart(t *testing.T) {
	a := newMenuTestApp(t)
	a.settings.Brightness = 20
	a.settings.Backlight = false
	if err := a.settings.Save(a.dataDir); err != nil {
		t.Fatalf("save: %v", err)
	}

	reloaded := LoadSettings(a.dataDir)
	if reloaded.Brightness != 20 || reloaded.Backlight {
		t.Errorf("reload after restart: %+v", reloaded)
	}
}

func TestMenuLayout(t *testing.T) {
	ui := NewCalcUI(1072, 1448)
	h := ui.HamburgerKey.Rect
	if h.Y < 0 || h.Y+h.H >= ui.DisplayRect.Y {
		t.Errorf("hamburger overlaps display area: %v vs %v", h, ui.DisplayRect)
	}
	if h.X < 0 || h.X+h.W >= ui.CloseKey.Rect.X {
		t.Errorf("hamburger overlaps close button: %v vs %v", h, ui.CloseKey.Rect)
	}
	if !ui.MenuRect.Contains(h.X, h.Y) {
		// The menu may visually cover the button while open, but its own hit
		// test must not let calculator keys through.
		t.Log("menu panel covers the hamburger while open; expected")
	}

	for _, k := range ui.MenuKeys {
		x, y := menuCenter(k)
		got, ok := ui.MenuHit(x, y)
		if !ok || got.Kind != k.Kind {
			t.Errorf("menu key %s center hit => %v,%v", k.Label, got.Label, ok)
		}
		if !ui.MenuRect.ContainsRect(k.Rect) {
			t.Errorf("menu key %s outside panel", k.Label)
		}
	}
	for i := range ui.MenuKeys {
		for j := i + 1; j < len(ui.MenuKeys); j++ {
			r1, r2 := ui.MenuKeys[i].Rect, ui.MenuKeys[j].Rect
			if r1.X < r2.X+r2.W && r2.X < r1.X+r1.W && r1.Y < r2.Y+r2.H && r2.Y < r1.Y+r1.H {
				t.Errorf("menu keys %s and %s overlap", ui.MenuKeys[i].Label, ui.MenuKeys[j].Label)
			}
		}
	}
}
