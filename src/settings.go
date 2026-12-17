package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Settings is the small, persistent state owned by the settings menu. It is
// deliberately independent of the Calculator: opening the menu must never
// touch the expression, result or lock state.
type Settings struct {
	Brightness int  // 1..24, KPW3 flIntensity range
	Backlight  bool // false => flIntensity 0
}

const (
	defaultBrightness = 12
	minBrightness     = 1
	maxBrightness     = 24
)

func DefaultSettings() Settings {
	return Settings{Brightness: defaultBrightness, Backlight: true}
}

func (s *Settings) clamp() {
	if s.Brightness < minBrightness || s.Brightness > maxBrightness {
		s.Brightness = defaultBrightness
	}
}

// settingsPath is inside the app's data directory, alongside its logs.
func settingsPath(dataDir string) string {
	return filepath.Join(dataDir, "settings.ini")
}

// LoadSettings reads the flat key=value file. A missing file yields defaults;
// a corrupt value falls back to the default rather than failing startup.
func LoadSettings(dataDir string) Settings {
	s := DefaultSettings()
	f, err := os.Open(settingsPath(dataDir))
	if err != nil {
		return s
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.ToLower(strings.TrimSpace(sc.Text()))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		i := strings.IndexByte(line, '=')
		if i < 0 {
			continue
		}
		key, val := strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+1:])
		switch key {
		case "brightness":
			if v, err := strconv.Atoi(val); err == nil {
				s.Brightness = v
			}
		case "backlight":
			switch val {
			case "1", "true", "yes", "on":
				s.Backlight = true
			case "0", "false", "no", "off":
				s.Backlight = false
			}
		}
	}
	s.clamp()
	return s
}

// Save writes the settings atomically so a power loss cannot leave a half
// file that would be misread on the next launch.
func (s *Settings) Save(dataDir string) error {
	s.clamp()
	tmp := settingsPath(dataDir) + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	fmt.Fprintf(f, "# kpw3-calc settings\nbrightness=%d\nbacklight=%t\n", s.Brightness, s.Backlight)
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, settingsPath(dataDir))
}

// StepBrightness moves one level and clamps at the ends.
func (s *Settings) StepBrightness(delta int) {
	s.Brightness += delta
	if s.Brightness < minBrightness {
		s.Brightness = minBrightness
	}
	if s.Brightness > maxBrightness {
		s.Brightness = maxBrightness
	}
}

// ToggleBacklight flips the switch. Brightness is kept, so switching back on
// restores the previously chosen level.
func (s *Settings) ToggleBacklight() {
	s.Backlight = !s.Backlight
}

// Intensity is the value actually written to the device: 0 when backlight is
// off, otherwise the chosen brightness.
func (s *Settings) Intensity() int {
	if !s.Backlight {
		return 0
	}
	return s.Brightness
}

type lipcRunner func(prop string, args ...string) error

// applyWith applies the settings through the supplied runner. Injecting the
// runner keeps this logic unit-testable without a Kindle.
func (s *Settings) applyWith(run lipcRunner) error {
	if run == nil {
		return nil
	}
	return run("com.lab126.powerd", "-i", "flIntensity", strconv.Itoa(s.Intensity()))
}

// Apply writes the settings to the device. In simulator builds deviceControls
// is false, so nothing is executed and the settings remain in memory.
func (s *Settings) Apply() error {
	if !deviceControls() {
		return nil
	}
	return s.applyWith(func(prop string, args ...string) error {
		cmdArgs := append([]string{prop}, args...)
		return exec.Command("lipc-set-prop", cmdArgs...).Run()
	})
}
