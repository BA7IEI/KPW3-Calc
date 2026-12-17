package main

import (
	"os"
	"strconv"
	"testing"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestSettingsPersistence(t *testing.T) {
	dir := t.TempDir()
	got := LoadSettings(dir)
	if got != (Settings{Brightness: defaultBrightness, Backlight: true}) {
		t.Fatalf("missing file should give defaults, got %+v", got)
	}

	want := Settings{Brightness: 18, Backlight: false}
	if err := want.Save(dir); err != nil {
		t.Fatalf("save: %v", err)
	}
	if got := LoadSettings(dir); got != want {
		t.Errorf("reload: got %+v, want %+v", got, want)
	}
}

func TestSettingsClampAndSteps(t *testing.T) {
	s := DefaultSettings()
	for i := 0; i < 40; i++ {
		s.StepBrightness(1)
	}
	if s.Brightness != maxBrightness {
		t.Errorf("brightness should clamp at %d, got %d", maxBrightness, s.Brightness)
	}
	for i := 0; i < 40; i++ {
		s.StepBrightness(-1)
	}
	if s.Brightness != minBrightness {
		t.Errorf("brightness should clamp at %d, got %d", minBrightness, s.Brightness)
	}

	s = Settings{Brightness: 9, Backlight: true}
	s.ToggleBacklight()
	if s.Backlight || s.Brightness != 9 {
		t.Errorf("toggle off should keep brightness: %+v", s)
	}
	if s.Intensity() != 0 {
		t.Errorf("backlight off should apply 0, got %d", s.Intensity())
	}
	s.ToggleBacklight()
	if !s.Backlight || s.Intensity() != 9 {
		t.Errorf("toggle back on should restore brightness: %+v", s)
	}
}

func TestSettingsLoadClampsCorruptValues(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, settingsPath(dir), "# kpw3-calc settings\nbrightness=999\nbacklight=maybe\n")
	got := LoadSettings(dir)
	if got.Brightness != defaultBrightness {
		t.Errorf("corrupt brightness should fall back, got %d", got.Brightness)
	}
	if !got.Backlight {
		t.Errorf("unknown backlight value should keep default true")
	}
}

func TestSettingsApplyWith(t *testing.T) {
	var gotProp string
	var gotArgs []string
	run := func(prop string, args ...string) error {
		gotProp = prop
		gotArgs = args
		return nil
	}

	s := Settings{Brightness: 17, Backlight: true}
	if err := s.applyWith(run); err != nil {
		t.Fatalf("applyWith: %v", err)
	}
	if gotProp != "com.lab126.powerd" || len(gotArgs) != 3 ||
		gotArgs[0] != "-i" || gotArgs[1] != "flIntensity" || gotArgs[2] != "17" {
		t.Errorf("on: prop=%q args=%v", gotProp, gotArgs)
	}

	s.ToggleBacklight()
	if err := s.applyWith(run); err != nil {
		t.Fatalf("applyWith off: %v", err)
	}
	if gotArgs[2] != "0" || strconv.Itoa(s.Intensity()) != "0" {
		t.Errorf("off should apply 0, got %v", gotArgs)
	}
}
