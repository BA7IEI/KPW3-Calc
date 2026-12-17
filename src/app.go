package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Stats records what the refresh path actually did, so behaviour can be
// checked from the log instead of by eye.
type Stats struct {
	Partial, Full, Errors, Keys, Ignored, Watchdog int
}

func (s Stats) String() string {
	return fmt.Sprintf("partial=%d full=%d keys=%d ignored=%d errors=%d watchdog=%d",
		s.Partial, s.Full, s.Keys, s.Ignored, s.Errors, s.Watchdog)
}

type App struct {
	cfg  *Config
	dsp  Display
	in   Input
	ui   *CalcUI
	calc *Calculator
	log  *Logger

	w, h    int
	surf    *Surface
	dataDir string

	pending          Rect
	sinceFull        int
	lastUpdate       time.Time
	stats            Stats
	exit             bool
	snapshot         []byte
	snapshotOK       bool
	homeOK           bool

	// Settings menu is deliberately separate from the Calculator state.
	settings Settings
	menuOpen bool
}

func NewApp(cfg *Config, dsp Display, in Input, dataDir string, log *Logger, homeOK bool) *App {
	return &App{
		cfg: cfg, dsp: dsp, in: in, dataDir: dataDir, log: log, homeOK: homeOK,
		settings: LoadSettings(dataDir),
	}
}

func (a *App) fullRect() Rect { return Rect{0, 0, a.w, a.h} }

func (a *App) snapshotPath() string { return a.dataDir + "/snapshot.raw" }
func (a *App) dirtyPath() string    { return a.dataDir + "/dirty" }
func (a *App) startedPath() string  { return a.dataDir + "/started" }

// Start takes the panel over. The framebuffer is snapshotted first so a clean
// exit (or `launch.sh stop` after a crash) can put back whatever was there —
// but only if what was there is worth putting back (see acquireSnapshot).
func (a *App) Start() error {
	a.w, a.h, _ = a.dsp.Geometry()
	a.ui = NewCalcUI(a.w, a.h)
	a.calc = NewCalculator()
	a.surf = NewSurface(a.w, a.h)
	a.ui.Draw(a.surf, a.calc)
	if err := a.settings.Apply(); err != nil {
		a.log.Printf("warning: could not apply saved settings: %v", err)
	}
	a.log.Printf("settings: brightness=%d backlight=%v", a.settings.Brightness, a.settings.Backlight)

	a.acquireSnapshot()
	if err := os.WriteFile(a.dirtyPath(), []byte("1\n"), 0o644); err != nil {
		a.log.Printf("warning: could not write dirty marker: %v", err)
	}
	os.Remove(a.startedPath())

	a.dsp.Blit(a.surf, a.fullRect())
	if err := a.dsp.Update(a.fullRect(), a.cfg.WaveformFull, a.cfg.FullUpdateMode == "full"); err != nil {
		return fmt.Errorf("first refresh: %w", err)
	}
	a.lastUpdate = time.Now()
	// launch.sh waits for this before reporting success. A stalled app must
	// never be left running: it holds the touch device, so "running but not
	// on screen" means a screen nobody can click.
	if err := os.WriteFile(a.startedPath(), []byte("1\n"), 0o644); err != nil {
		a.log.Printf("warning: could not write started marker: %v", err)
	}
	a.log.Printf("started: %s", a.dsp.Describe())
	a.log.Printf("layout: display=%v keys=%d", a.ui.DisplayRect, len(a.ui.Keys))
	return nil
}

// acquireSnapshot decides what leaving the app should put back on screen.
//
// The strip at the top (status bar + shelf toolbar) is never repainted by
// appmgrd, so it is the one part we cannot ask the framework to fix. A snapshot
// is only trusted when the screen has stopped changing and the strip looks
// like sparse chrome rather than artwork or a blank page.
func (a *App) acquireSnapshot() {
	_, _, stride := a.dsp.Geometry()
	raw := a.dsp.Raw()
	os.Remove(a.snapshotPath())

	if !a.homeOK {
		a.log.Printf("snapshot: the shelf was never reached, so there is nothing to restore on exit")
		return
	}
	if !a.cfg.VerifySnapshot {
		a.keepSnapshot(raw)
		a.log.Printf("snapshot: verification disabled, trusting the screen as it is")
		return
	}

	settle := time.Duration(a.cfg.SnapshotSettleMs) * time.Millisecond
	maxWait := time.Duration(a.cfg.SnapshotMaxWaitMs) * time.Millisecond
	read := func() []byte { return a.dsp.Raw() }
	for i := 1; i <= a.cfg.SnapshotAttempts; i++ {
		stable := waitStable(read, settle, maxWait)
		ok, detail := chromeVerdict(raw, stride, a.w, a.cfg.ChromeTop, a.cfg.ChromeRows,
			a.cfg.ChromeMinInk, a.cfg.ChromeMaxInk)
		a.log.Printf("snapshot attempt %d/%d: settled=%v, %s", i, a.cfg.SnapshotAttempts, stable, detail)
		if stable && ok {
			a.keepSnapshot(raw)
			return
		}
		time.Sleep(settle)
	}
	a.log.Printf("snapshot: no trustworthy picture of the top strip; " +
		"exit will restart the framework instead of restoring")
}

func (a *App) keepSnapshot(raw []byte) {
	a.snapshot = make([]byte, len(raw))
	copy(a.snapshot, raw)
	a.snapshotOK = true
	if err := os.WriteFile(a.snapshotPath(), a.snapshot, 0o644); err != nil {
		a.log.Printf("warning: could not save snapshot: %v", err)
	}
}

// Run pumps touch events, the refresh scheduler and the watchdog until the
// close button is pressed, the input source ends, or ctx is cancelled.
func (a *App) Run(ctx context.Context) error {
	events := a.in.Events()
	tick := time.NewTicker(15 * time.Millisecond)
	// Fast enough that a framework repaint shows up as a blink rather than a
	// hole in the UI, cheap enough to run forever (one memcmp per tick).
	watch := time.NewTicker(700 * time.Millisecond)
	defer tick.Stop()
	defer watch.Stop()

	for {
		select {
		case <-ctx.Done():
			a.log.Printf("shutdown requested by signal")
			return nil
		case ev, ok := <-events:
			if !ok {
				a.log.Printf("input source ended")
				return nil
			}
			if ev.Kind == TouchDown {
				a.onTap(ev.X, ev.Y)
				if a.exit {
					a.log.Printf("close button pressed")
					return nil
				}
			}
		case <-tick.C:
			a.pump()
		case <-watch.C:
			a.verify()
		}
	}
}

func (a *App) onTap(x, y int) {
	if a.menuOpen {
		a.onMenuTap(x, y)
		return
	}
	k, ok := a.ui.Hit(x, y)
	if !ok {
		return
	}
	a.stats.Keys++
	if k.Kind == KeyClose {
		a.exit = true
		return
	}
	if k.Kind == KeyMenu {
		a.openMenu()
		return
	}
	// The engine is the single source of truth: after '=' (or an error) every
	// key except Clear is ignored so the complete expression and its result
	// stay on screen. Log it so a real-device check can prove the taps landed.
	if a.calc.Locked() && k.Kind != KeyClear {
		a.stats.Ignored++
		a.log.Printf("key=%s ignored (result locked, expression=%q result=%q)",
			k.Label, a.calc.Expr, a.calc.Display)
		return
	}
	a.onKey(k)
	// The result area and the tapped button are the only things that can have
	// changed; refresh just those instead of the whole panel.
	a.pending.Add(a.ui.DisplayRect)
	a.pending.Add(k.Rect)
}

// openMenu draws the settings overlay onto the backing surface and refreshes
// only the panel rectangle. The Calculator is never touched, so a locked
// result survives opening and closing the menu unchanged.
func (a *App) openMenu() {
	a.menuOpen = true
	a.ui.DrawMenu(a.surf, &a.settings)
	a.pending.Add(a.ui.MenuRect)
	a.log.Printf("menu: opened (brightness=%d backlight=%v)", a.settings.Brightness, a.settings.Backlight)
}

func (a *App) closeMenu() {
	a.menuOpen = false
	// Rebuild the base picture in memory (cheap); only the panel was covered.
	a.ui.Draw(a.surf, a.calc)
	a.pending.Add(a.ui.MenuRect)
	a.log.Printf("menu: closed (expression=%q result=%q locked=%v)",
		a.calc.Expr, a.calc.Display, a.calc.Locked())
}

func (a *App) onMenuTap(x, y int) {
	k, ok := a.ui.MenuHit(x, y)
	if !ok {
		if !a.ui.MenuRect.Contains(x, y) {
			a.closeMenu() // tap outside the panel closes it
		}
		return
	}
	a.stats.Keys++
	switch k.Kind {
	case KeyMenuClose:
		a.closeMenu()
		return
	case KeyBrightnessDown, KeyBrightnessUp:
		delta := -1
		if k.Kind == KeyBrightnessUp {
			delta = 1
		}
		a.settings.StepBrightness(delta)
	case KeyBacklightToggle:
		a.settings.ToggleBacklight()
	}
	if err := a.settings.Save(a.dataDir); err != nil {
		a.log.Printf("menu: save settings failed: %v", err)
	}
	if err := a.settings.Apply(); err != nil {
		a.log.Printf("menu: apply settings failed: %v", err)
	}
	// Repaint the panel in memory, but refresh only the row that changed.
	a.ui.DrawMenu(a.surf, &a.settings)
	row := a.ui.MenuBrightnessRow
	if k.Kind == KeyBacklightToggle {
		row = a.ui.MenuBacklightRow
	}
	a.pending.Add(row)
	a.log.Printf("menu: %s -> brightness=%d backlight=%v",
		k.Label, a.settings.Brightness, a.settings.Backlight)
}

func (a *App) onKey(k Key) {
	switch k.Kind {
	case KeyDigit:
		if k.Digit == '.' {
			a.calc.Decimal()
		} else {
			a.calc.Digit(k.Digit)
		}
	case KeyOp:
		a.calc.Operator(k.Op)
	case KeyEquals:
		a.calc.Equals()
	case KeyClear:
		a.calc.Clear()
	case KeyBackspace:
		a.calc.Backspace()
	}
	a.ui.Draw(a.surf, a.calc)
	a.log.Printf("key=%s display=%s expression=%q showResult=%v",
		k.Label, a.calc.Display, a.calc.Expression(), a.calc.ShowResult)
}

// pump sends at most one physical update per MinUpdateInterval, refreshing the
// smallest region covering the change, with a full de-ghost pass every N keys.
func (a *App) pump() {
	if time.Since(a.lastUpdate) < time.Duration(a.cfg.MinUpdateInterval)*time.Millisecond {
		return
	}

	if a.sinceFull >= a.cfg.FullRefreshEvery-1 {
		full := a.fullRect()
		a.dsp.Blit(a.surf, full)
		a.note(a.dsp.Update(full, a.cfg.WaveformFull, a.cfg.FullUpdateMode == "full"))
		a.stats.Full++
		a.sinceFull = 0
		a.pending = Rect{}
		a.lastUpdate = time.Now()
		return
	}

	if a.pending.Empty() {
		return
	}
	r := a.pending.Clamp(a.w, a.h)
	if r.Empty() {
		a.pending = Rect{}
		return
	}
	a.dsp.Blit(a.surf, r)
	a.note(a.dsp.Update(r.Align(a.cfg.AlignRegion, a.w, a.h), a.cfg.WaveformDraw, false))
	a.stats.Partial++
	a.sinceFull++
	a.pending = Rect{}
	a.lastUpdate = time.Now()
}

func (a *App) note(err error) {
	if err != nil {
		a.stats.Errors++
		a.log.Printf("update failed: %v", err)
	}
}

// verify notices the framework painting over our UI and puts it back. With the
// touch panel grabbed and the screensaver held off this should be rare, but
// framework 5.13.5 does repaint the content area about once a minute.
func (a *App) verify() {
	if a.stats.Watchdog > 200 {
		return
	}
	_, _, stride := a.dsp.Geometry()
	diff := a.surf.DiffAgainst(a.dsp.Raw(), stride)
	if diff.Empty() {
		return
	}
	a.stats.Watchdog++
	a.log.Printf("watchdog: %d px repainted underneath us, restoring %dx%d @%d,%d",
		diff.Area(), diff.W, diff.H, diff.X, diff.Y)
	a.dsp.Blit(a.surf, diff)
	a.pending.Add(diff)
}

// Abort gives the panel back without touching it. Used when Start fails
// before anything was painted.
func (a *App) Abort() {
	if a.in != nil {
		a.in.Close()
	}
	setScreensaverPrevent(false)
	os.Remove(a.dirtyPath())
	os.Remove(a.snapshotPath())
	os.Remove(a.startedPath())
	a.log.Printf("aborted before painting, panel left untouched")
	if a.cfg.GoHomeOnExit {
		tryGoHome(a.cfg.HomeRetries, a.log)
	}
}

// Shutdown restores the screen, releases the panel and returns to the shelf.
func (a *App) Shutdown() {
	if a.in != nil {
		a.in.Close()
	}
	if a.snapshotOK && a.snapshot != nil {
		copy(a.dsp.Raw(), a.snapshot)
		if err := a.dsp.Update(a.fullRect(), a.cfg.WaveformFull, false); err != nil {
			a.log.Printf("restore refresh failed: %v", err)
		}
		time.Sleep(700 * time.Millisecond)
	} else {
		a.log.Printf("nothing restored: no trustworthy snapshot, the framework restart will repaint the top strip")
	}
	setScreensaverPrevent(false)
	os.Remove(a.dirtyPath())
	os.Remove(a.snapshotPath())
	os.Remove(a.startedPath())
	a.log.Printf("stats: %s", a.stats)
	if !a.cfg.GoHomeOnExit {
		return
	}
	if a.snapshotOK {
		gotoHome(a.cfg.HomeRetries, a.log)
		return
	}
	// The fast path only switches the foreground app; it does not repaint the
	// strip we may have scribbled on. A framework restart does.
	restartFramework(a.log)
}

// ---------------------------------------------------------------- device ---

func setScreensaverPrevent(on bool) {
	if !deviceControls() {
		return
	}
	v := "0"
	if on {
		v = "1"
	}
	exec.Command("lipc-set-prop", "-i", "com.lab126.powerd", "preventScreenSaver", v).Run()
}

func activeApp() string {
	out, err := exec.Command("lipc-get-prop", "com.lab126.appmgrd", "activeApp").Output()
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(strings.Trim(string(out), "[]\r\n ")))
}

func isHomeApp(s string) bool {
	return strings.Contains(s, "booklet.home") || strings.Contains(s, "kppmainapp")
}

// frameworkRunning asks upstart whether the UI stack is up. A stopped
// framework still answers lipc queries from cached state, so activeApp is not
// a usable liveness probe — the job status is.
func frameworkRunning() bool {
	if !deviceControls() {
		return true
	}
	out, err := exec.Command("status", "framework").Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "running")
}

// tryGoHome asks appmgrd for the shelf and reports whether it got there. It
// never restarts anything: a caller still setting up must be able to fail here
// without pulling the UI stack out from under itself.
func tryGoHome(retries int, log *Logger) bool {
	if !deviceControls() {
		return true
	}
	uris := []string{
		"app://com.lab126.booklet.home",
		"app://com.lab126.KPPMainApp?view=KPP_LIBRARY",
	}
	for i := 0; i < retries; i++ {
		for _, uri := range uris {
			exec.Command("lipc-set-prop", "com.lab126.appmgrd", "start", uri).Run()
			if app := activeApp(); isHomeApp(app) {
				log.Printf("back on the shelf (activeApp=%s)", app)
				return true
			}
		}
		time.Sleep(time.Second)
	}
	log.Printf("appmgrd would not switch to the shelf (activeApp=%s)", activeApp())
	return false
}

func gotoHome(retries int, log *Logger) {
	if tryGoHome(retries, log) {
		return
	}
	log.Printf("appmgrd fast path did not reach the shelf, restarting framework")
	restartFramework(log)
}

func restartFramework(log *Logger) {
	if !deviceControls() {
		return
	}
	exec.Command("restart", "framework").Run()
	time.Sleep(3 * time.Second)
	if !frameworkRunning() {
		// `restart` on an already stopped job leaves it stopped. Without this
		// the user is left with a blank screen and no way to recover but SSH.
		log.Printf("framework did not come back after restart, starting it explicitly")
		exec.Command("start", "framework").Run()
		time.Sleep(8 * time.Second)
	}
	log.Printf("framework %s (activeApp=%s)",
		map[bool]string{true: "running", false: "STILL NOT RUNNING"}[frameworkRunning()],
		activeApp())
}
