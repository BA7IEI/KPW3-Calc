package main

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// Config is a flat key = value file. Sections and comments are ignored, which
// keeps it readable for BusyBox-style editing over SSH.
type Config struct {
	// Geometry: 0 means "ask the framebuffer".
	Width  int
	Height int

	// Touch input
	TouchDevice string
	GrabTouch   bool
	SwapXY      bool
	MirrorX     bool
	MirrorY     bool

	// E-ink refresh strategy
	WaveformDraw      string // auto|du|gl16|gc16|reagl  (in-progress strokes)
	WaveformFinal     string // quality pass when a stroke ends
	WaveformFull      string // de-ghost pass over the whole screen
	FullUpdateMode    string // partial|full
	FullRefreshEvery  int    // de-ghost after this many partial updates
	MinUpdateInterval int    // ms between two physical updates
	AlignRegion       int    // round update regions out to this many pixels

	// Behaviour
	PreventScreensaver bool
	DebugOverlay       bool
	GoHomeOnStart      bool
	GoHomeOnExit       bool
	StartSettleSeconds int
	HomeRetries        int

	// The strip at the top that appmgrd never repaints (status bar + shelf
	// toolbar). Used to verify that a snapshot is safe to restore on exit.
	ChromeTop  int
	ChromeRows int

	// Snapshot trust. The strip is only accepted as "the shelf is really
	// there" when the share of inked pixels in both halves falls inside this
	// window; a settled home screen measures about 8%, a strip covered by
	// artwork or captured mid-paint measures 60-80%, a blank one 0%.
	ChromeMinInk float64
	ChromeMaxInk float64

	// VerifySnapshot = false trusts whatever is on screen. Only useful if the
	// strip on your firmware looks nothing like the KPW3 default.
	VerifySnapshot    bool
	SnapshotAttempts  int
	SnapshotSettleMs  int
	SnapshotMaxWaitMs int

	DataDir string
	LogFile string
}

func DefaultConfig() *Config {
	return &Config{
		TouchDevice:        "",
		GrabTouch:          true,
		WaveformDraw:       "du",
		WaveformFinal:      "du",
		WaveformFull:       "gc16",
		FullUpdateMode:     "partial",
		FullRefreshEvery:   8,
		MinUpdateInterval:  90,
		AlignRegion:        8,
		PreventScreensaver: true,
		DebugOverlay:       false,
		GoHomeOnStart:      true,
		GoHomeOnExit:       true,
		StartSettleSeconds: 2,
		HomeRetries:        4,
		ChromeTop:          43,
		ChromeRows:         121,
		ChromeMinInk:       1,
		ChromeMaxInk:       35,
		VerifySnapshot:     true,
		SnapshotAttempts:   3,
		SnapshotSettleMs:   600,
		SnapshotMaxWaitMs:  3000,
	}
}

func parseBool(s string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}

func parseInt(s string, def int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		return v
	}
	return def
}

func parseFloat(s string, def float64) float64 {
	if v, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
		return v
	}
	return def
}

// LoadConfig reads path if it exists; a missing file simply yields defaults.
func LoadConfig(path string) (*Config, error) {
	c := DefaultConfig()
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return c, nil
		}
		return c, err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") ||
			strings.HasPrefix(line, "[") {
			continue
		}
		i := strings.Index(line, "=")
		if i < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:i]))
		val := strings.TrimSpace(line[i+1:])
		switch key {
		case "width":
			c.Width = parseInt(val, c.Width)
		case "height":
			c.Height = parseInt(val, c.Height)
		case "touch_device":
			c.TouchDevice = val
		case "grab_touch":
			c.GrabTouch = parseBool(val, c.GrabTouch)
		case "swap_xy":
			c.SwapXY = parseBool(val, c.SwapXY)
		case "mirror_x":
			c.MirrorX = parseBool(val, c.MirrorX)
		case "mirror_y":
			c.MirrorY = parseBool(val, c.MirrorY)
		case "waveform_draw":
			c.WaveformDraw = strings.ToLower(val)
		case "waveform_final":
			c.WaveformFinal = strings.ToLower(val)
		case "waveform_full":
			c.WaveformFull = strings.ToLower(val)
		case "full_update_mode":
			c.FullUpdateMode = strings.ToLower(val)
		case "full_refresh_every":
			c.FullRefreshEvery = parseInt(val, c.FullRefreshEvery)
		case "min_update_interval_ms":
			c.MinUpdateInterval = parseInt(val, c.MinUpdateInterval)
		case "align_region":
			c.AlignRegion = parseInt(val, c.AlignRegion)
		case "prevent_screensaver":
			c.PreventScreensaver = parseBool(val, c.PreventScreensaver)
		case "debug_overlay":
			c.DebugOverlay = parseBool(val, c.DebugOverlay)
		case "go_home_on_start":
			c.GoHomeOnStart = parseBool(val, c.GoHomeOnStart)
		case "go_home_on_exit":
			c.GoHomeOnExit = parseBool(val, c.GoHomeOnExit)
		case "start_settle_seconds":
			c.StartSettleSeconds = parseInt(val, c.StartSettleSeconds)
		case "home_retries":
			c.HomeRetries = parseInt(val, c.HomeRetries)
		case "chrome_top":
			c.ChromeTop = parseInt(val, c.ChromeTop)
		case "chrome_rows":
			c.ChromeRows = parseInt(val, c.ChromeRows)
		case "chrome_min_ink_pct":
			c.ChromeMinInk = parseFloat(val, c.ChromeMinInk)
		case "chrome_max_ink_pct":
			c.ChromeMaxInk = parseFloat(val, c.ChromeMaxInk)
		case "verify_snapshot":
			c.VerifySnapshot = parseBool(val, c.VerifySnapshot)
		case "snapshot_attempts":
			c.SnapshotAttempts = parseInt(val, c.SnapshotAttempts)
		case "snapshot_settle_ms":
			c.SnapshotSettleMs = parseInt(val, c.SnapshotSettleMs)
		case "snapshot_max_wait_ms":
			c.SnapshotMaxWaitMs = parseInt(val, c.SnapshotMaxWaitMs)
		case "data_dir":
			c.DataDir = val
		case "log_file":
			c.LogFile = val
		}
	}
	if c.FullRefreshEvery < 1 {
		c.FullRefreshEvery = 1
	}
	if c.MinUpdateInterval < 10 {
		c.MinUpdateInterval = 10
	}
	if c.AlignRegion < 1 {
		c.AlignRegion = 1
	}
	if c.SnapshotAttempts < 1 {
		c.SnapshotAttempts = 1
	}
	if c.ChromeMaxInk <= c.ChromeMinInk {
		c.ChromeMinInk, c.ChromeMaxInk = 1, 35
	}
	return c, sc.Err()
}
