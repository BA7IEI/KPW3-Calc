package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	// KUAL hands us a minimal PATH and lipc lives in /usr/bin.
	os.Setenv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:"+os.Getenv("PATH"))

	var (
		configPath = flag.String("config", "", "path to config.ini (default: next to the binary)")
		mode       = flag.String("mode", "run", "run | probe | selftest | demo | touchlog | restore | snapcheck | dump")
		dumpPath   = flag.String("dump", "", "write the panel as raw grey8 (width*height) before exiting")
		dumpAfter  = flag.String("dumpafter", "", "write the panel again after shutdown, to check what the exit path left behind")
		pngPath    = flag.String("png", "", "simulator build only: write the panel as PNG")
		mapPath    = flag.String("updatemap", "", "simulator build only: write refreshed regions as PNG")
		hold       = flag.Int("hold", 0, "keep the picture on screen this many seconds before shutting down")
		seconds    = flag.Int("seconds", 20, "touchlog: how long to listen")
		seedHome   = flag.Bool("seedhome", false, "simulator build only: start from a fake shelf instead of a blank page")
		exprArg    = flag.String("expr", "", "selftest: override the expression drawn (for rendering regressions)")
		resultArg  = flag.String("result", "", "selftest: override the result line")
		verbose    = flag.Bool("v", false, "mirror the log to stderr")
	)
	flag.Parse()

	exe, err := os.Executable()
	base := "."
	if err == nil {
		base = filepath.Dir(exe)
	}
	cfgPath := *configPath
	if cfgPath == "" {
		cfgPath = filepath.Join(base, "config.ini")
	}
	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config %s: %v\n", cfgPath, err)
		os.Exit(1)
	}
	dataDir := cfg.DataDir
	if dataDir == "" {
		dataDir = filepath.Join(base, "data")
	}
	os.MkdirAll(dataDir, 0o755)
	logPath := cfg.LogFile
	if logPath == "" {
		logPath = filepath.Join(dataDir, "app.log")
	}
	log := NewLogger(logPath, *verbose)
	defer log.Close()

	switch *mode {
	case "probe":
		os.Exit(modeProbe(cfg))
	case "selftest":
		os.Exit(modeSelftest(cfg, *dumpPath, *pngPath, *mapPath, *exprArg, *resultArg))
	case "menudemo":
		os.Exit(modeMenuDemo(cfg, dataDir, *dumpPath, *pngPath, *hold))
	case "restore":
		os.Exit(modeRestore(cfg, dataDir, log))
	case "snapcheck":
		os.Exit(modeSnapCheck(cfg, *dumpPath))
	case "dump":
		os.Exit(modeDump(cfg, *dumpPath))
	case "touchlog":
		os.Exit(modeTouchLog(cfg, *seconds))
	case "demo", "run":
		os.Exit(modeRun(cfg, dataDir, log, *mode == "demo", *dumpPath, *pngPath, *mapPath, *hold, *seedHome, *dumpAfter))
	default:
		fmt.Fprintf(os.Stderr, "unknown mode %q\n", *mode)
		os.Exit(2)
	}
}

// ------------------------------------------------------------------ probe ---

func modeProbe(cfg *Config) int {
	dsp, err := newDisplay(cfg)
	if err != nil {
		fmt.Println("display:", err)
		return 1
	}
	defer dsp.Close()

	w, h, stride := dsp.Geometry()
	fmt.Println(dsp.Describe())
	fmt.Printf("geometry: %dx%d, stride=%d, visible bytes=%d\n", w, h, stride, w*h)
	fmt.Println("waveform indices:")
	for _, n := range []string{"init", "du", "du4", "gc16", "gc4", "gl16", "gl16f", "gl4", "reagl", "reagld"} {
		fmt.Printf("  %-8s = %d\n", n, dsp.WaveformIndex(n))
	}

	in, err := newInput(cfg, w, h)
	if err != nil {
		fmt.Println("touch:", err)
	} else {
		fmt.Println("touch:", in.Describe())
		in.Close()
	}
	return 0
}

// --------------------------------------------------------------- selftest ---

// modeSelftest paints the calculator with a known state and performs one full
// and one partial refresh, so a screenshot can be compared against expectations.
func modeSelftest(cfg *Config, dumpPath, pngPath, mapPath, exprOverride, resultOverride string) int {
	dsp, err := newDisplay(cfg)
	if err != nil {
		fmt.Println("display:", err)
		return 1
	}
	defer dsp.Close()

	w, h, _ := dsp.Geometry()
	ui := NewCalcUI(w, h)
	calc := NewCalculator()
	// A deliberately long expression exercises wrapping and the result line.
	calc.Expr = "12345+67890*12345+67890-1234.5="
	calc.Display = "955845.5"
	calc.Accum = 955845.5
	calc.ShowResult = true
	if exprOverride != "" {
		calc.Expr = exprOverride
	}
	if resultOverride != "" {
		calc.Display = resultOverride
	}
	surf := NewSurface(w, h)
	ui.Draw(surf, calc)

	full := Rect{0, 0, w, h}
	dsp.Blit(surf, full)
	if err := dsp.Update(full, cfg.WaveformFull, cfg.FullUpdateMode == "full"); err != nil {
		fmt.Println("full refresh:", err)
		return 1
	}
	time.Sleep(900 * time.Millisecond)

	// A small partial refresh, to prove region updates work.
	spot := ui.DisplayRect
	dsp.Blit(surf, spot)
	if err := dsp.Update(spot.Align(cfg.AlignRegion, w, h), "du", false); err != nil {
		fmt.Println("partial refresh:", err)
		return 1
	}
	time.Sleep(600 * time.Millisecond)

	fmt.Println("selftest ok:", dsp.Describe())
	emitOutputs(dsp, surf, dumpPath, pngPath, mapPath)
	return 0
}

// -------------------------------------------------------------- menudemo ---

// modeMenuDemo shows the calculator with a locked result and the settings
// menu open. It exists so the menu can be screenshotted on the real device
// without a finger; the normal app refreshes only MenuRect when opening it.
func modeMenuDemo(cfg *Config, dataDir, dumpPath, pngPath string, hold int) int {
	dsp, err := newDisplay(cfg)
	if err != nil {
		fmt.Println("display:", err)
		return 1
	}
	defer dsp.Close()

	w, h, _ := dsp.Geometry()
	ui := NewCalcUI(w, h)
	calc := NewCalculator()
	calc.Expr = "9/2="
	calc.Display = "4.5"
	calc.ShowResult = true
	surf := NewSurface(w, h)
	ui.Draw(surf, calc)
	st := LoadSettings(dataDir)
	ui.DrawMenu(surf, &st)

	full := Rect{0, 0, w, h}
	dsp.Blit(surf, full)
	if err := dsp.Update(full, cfg.WaveformFull, cfg.FullUpdateMode == "full"); err != nil {
		fmt.Println("refresh:", err)
		return 1
	}
	if hold > 0 {
		time.Sleep(time.Duration(hold) * time.Second)
	}
	emitOutputs(dsp, surf, dumpPath, pngPath, "")
	return 0
}

// ------------------------------------------------------------------ dump ---

func dumpPanel(dsp Display, path string) error {
	w, h, stride := dsp.Geometry()
	out := make([]byte, w*h)
	raw := dsp.Raw()
	for y := 0; y < h; y++ {
		copy(out[y*w:(y+1)*w], raw[y*stride:y*stride+w])
	}
	return os.WriteFile(path, out, 0o644)
}

func modeDump(cfg *Config, dumpPath string) int {
	if dumpPath == "" {
		fmt.Println("need -dump <path>")
		return 2
	}
	dsp, err := newDisplay(cfg)
	if err != nil {
		fmt.Println("display:", err)
		return 1
	}
	defer dsp.Close()

	if err := dumpPanel(dsp, dumpPath); err != nil {
		fmt.Println("dump:", err)
		return 1
	}
	w, h, _ := dsp.Geometry()
	fmt.Printf("dumped %dx%d to %s\n", w, h, dumpPath)
	return 0
}

// -------------------------------------------------------------- snapcheck ---

func modeSnapCheck(cfg *Config, dumpPath string) int {
	dsp, err := newDisplay(cfg)
	if err != nil {
		fmt.Println("display:", err)
		return 1
	}
	defer dsp.Close()

	w, h, stride := dsp.Geometry()
	settle := time.Duration(cfg.SnapshotSettleMs) * time.Millisecond
	maxWait := time.Duration(cfg.SnapshotMaxWaitMs) * time.Millisecond

	stable := waitStable(func() []byte { return dsp.Raw() }, settle, maxWait)
	ok, detail := chromeVerdict(dsp.Raw(), stride, w, cfg.ChromeTop, cfg.ChromeRows,
		cfg.ChromeMinInk, cfg.ChromeMaxInk)

	fmt.Printf("settled  = %v (two samples %v apart agreed)\n", stable, settle)
	fmt.Printf("chrome   = %s\n", detail)
	fmt.Printf("verdict  = %v\n", ok)
	if ok && stable {
		fmt.Println("exit would restore this screen")
	} else {
		fmt.Println("exit would restart the framework instead of restoring")
	}

	if dumpPath != "" {
		if err := dumpPanel(dsp, dumpPath); err != nil {
			fmt.Println("dump:", err)
		} else {
			fmt.Printf("dumped %dx%d to %s\n", w, h, dumpPath)
		}
	}
	return 0
}

// ---------------------------------------------------------------- restore ---

func modeRestore(cfg *Config, dataDir string, log *Logger) int {
	if _, err := os.Stat(dataDir + "/dirty"); err != nil {
		fmt.Println("no dirty marker, screen was left clean")
		return 0
	}
	// The marker is consumed here whatever happens next, so a failed repair is
	// never retried against a stale picture.
	os.Remove(dataDir + "/dirty")
	os.Remove(dataDir + "/started")

	data, err := os.ReadFile(dataDir + "/snapshot.raw")
	os.Remove(dataDir + "/snapshot.raw")
	if err != nil {
		fmt.Println("no snapshot to restore:", err)
		restartFramework(log)
		return 0
	}

	dsp, err := newDisplay(cfg)
	if err != nil {
		fmt.Println("display:", err)
		restartFramework(log)
		return 0
	}
	defer dsp.Close()

	w, h, stride := dsp.Geometry()
	raw := dsp.Raw()
	if len(data) != len(raw) {
		fmt.Printf("snapshot size %d does not match framebuffer %d\n", len(data), len(raw))
		restartFramework(log)
		return 0
	}
	if cfg.VerifySnapshot {
		ok, detail := chromeVerdict(data, stride, w, cfg.ChromeTop, cfg.ChromeRows,
			cfg.ChromeMinInk, cfg.ChromeMaxInk)
		log.Printf("restore: %s", detail)
		if !ok {
			fmt.Println("stored snapshot does not look like a finished shelf:", detail)
			restartFramework(log)
			return 0
		}
	}

	copy(raw, data)
	if err := dsp.Update(Rect{0, 0, w, h}, cfg.WaveformFull, false); err != nil {
		fmt.Println("refresh:", err)
		restartFramework(log)
		return 0
	}
	time.Sleep(700 * time.Millisecond)
	setScreensaverPrevent(false)
	log.Printf("restored snapshot after unclean exit")
	fmt.Println("snapshot restored")
	return 0
}

// --------------------------------------------------------------- touchlog ---

func modeTouchLog(cfg *Config, seconds int) int {
	dsp, err := newDisplay(cfg)
	if err != nil {
		fmt.Println("display:", err)
		return 1
	}
	w, h, _ := dsp.Geometry()
	dsp.Close()

	in, err := newInput(cfg, w, h)
	if err != nil {
		fmt.Println("touch:", err)
		return 1
	}
	defer in.Close()
	fmt.Println(in.Describe())

	raw := func(typ, code uint16, val int32) {
		fmt.Printf("  raw type=0x%02x code=0x%03x value=%d\n", typ, code, val)
	}
	if rl, ok := in.(RawLogger); ok {
		rl.SetRawLogger(raw)
	}

	deadline := time.After(time.Duration(seconds) * time.Second)
	fmt.Printf("listening for %ds -- touch the panel\n", seconds)
	for {
		select {
		case ev, ok := <-in.Events():
			if !ok {
				return 0
			}
			kind := "move"
			switch ev.Kind {
			case TouchDown:
				kind = "DOWN"
			case TouchUp:
				kind = "UP"
			}
			fmt.Printf("%-5s x=%d y=%d\n", kind, ev.X, ev.Y)
		case <-deadline:
			fmt.Println("done")
			return 0
		}
	}
}

// -------------------------------------------------------------------- run ---

func modeRun(cfg *Config, dataDir string, log *Logger, demo bool,
	dumpPath, pngPath, mapPath string, hold int, seedHome bool, dumpAfter string) int {

	dsp, err := newDisplay(cfg)
	if err != nil {
		fmt.Println("display:", err)
		return 1
	}
	defer dsp.Close()

	if seedHome {
		if s, ok := dsp.(Seeder); ok {
			s.SeedHome()
			log.Printf("seeded a fake shelf into the simulated panel")
		}
	}

	w, h, _ := dsp.Geometry()

	// Refuse to touch the panel at all if the UI stack is not running. Once we
	// grab the touch device and paint the framebuffer the user has no way left
	// to get out of the app, so a stopped framework would mean a brick until
	// someone SSHes in.
	if deviceControls() && !frameworkRunning() {
		fmt.Println("framework is not running; refusing to take the panel")
		fmt.Println("start it first:  start framework")
		log.Printf("aborted: framework is not running")
		return 1
	}

	// Put the shelf underneath us *before* grabbing anything. Grabbing the
	// touch device first and then failing to switch the foreground app leaves
	// a KUAL menu on screen that nobody can click — exactly what a "frozen"
	// app looks like.
	homeOK := !cfg.GoHomeOnStart
	if cfg.GoHomeOnStart {
		homeOK = tryGoHome(2, log)
		if !homeOK {
			log.Printf("could not reach the shelf; carrying on, exit will restart the framework")
		}
		time.Sleep(time.Duration(cfg.StartSettleSeconds) * time.Second)
	}
	if cfg.PreventScreensaver {
		setScreensaverPrevent(true)
	}

	var in Input
	if !demo {
		in, err = newInput(cfg, w, h)
		if err != nil {
			fmt.Println("touch:", err)
			log.Printf("aborted: %v", err)
			return 1
		}
	}

	app := NewApp(cfg, dsp, in, dataDir, log, homeOK)
	if err := app.Start(); err != nil {
		fmt.Println("start:", err)
		log.Printf("aborted: %v", err)
		app.Abort()
		return 1
	}

	if demo {
		app.in = newScriptInput(demoScript(app.ui))
		log.Printf("input: %s", app.in.Describe())
	} else {
		log.Printf("input: %s", in.Describe())
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sig := make(chan os.Signal, 2)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sig
		cancel()
	}()

	app.Run(ctx)

	if hold > 0 {
		time.Sleep(time.Duration(hold) * time.Second)
	}
	emitOutputs(dsp, app.surf, dumpPath, pngPath, mapPath)
	app.Shutdown()
	if dumpAfter != "" {
		if err := dumpPanel(dsp, dumpAfter); err != nil {
			fmt.Println("dumpafter:", err)
		} else {
			w, h, _ := dsp.Geometry()
			fmt.Printf("dumped %dx%d to %s (after shutdown)\n", w, h, dumpAfter)
		}
	}
	return 0
}

// emitOutputs writes whatever the caller asked to inspect.
func emitOutputs(dsp Display, surf *Surface, dumpPath, pngPath, mapPath string) {
	if dumpPath != "" {
		if err := dumpPanel(dsp, dumpPath); err != nil {
			fmt.Println("dump:", err)
		} else {
			w, h, _ := dsp.Geometry()
			fmt.Printf("dumped %dx%d to %s\n", w, h, dumpPath)
		}
	}
	if sn, ok := dsp.(Snapshotter); ok {
		if pngPath != "" {
			if err := sn.SnapshotPNG(pngPath); err != nil {
				fmt.Println("png:", err)
			} else {
				fmt.Println("wrote", pngPath)
			}
		}
		if mapPath != "" {
			if err := sn.UpdateMapPNG(mapPath); err != nil {
				fmt.Println("png:", err)
			} else {
				fmt.Println("wrote", mapPath)
				for _, l := range sn.UpdateLog() {
					fmt.Println("  ", l)
				}
			}
		}
	}
}

// ------------------------------------------------------------ demo script ---

func tapKey(k Key) []scriptStep {
	return tapSteps(k.Rect.X+k.Rect.W/2, k.Rect.Y+k.Rect.H/2, 70*time.Millisecond)
}

// demoScript drives the app the way a finger would: 123 + 45 = 168, then a
// clear, then 9 / 2 = 4.5 so the final screen shows a fractional result.
func demoScript(ui *CalcUI) []scriptStep {
	var steps []scriptStep
	steps = append(steps, pause(300*time.Millisecond))

	press := func(kind KeyKind, d byte, op CalcOp) {
		var k Key
		var ok bool
		switch kind {
		case KeyDigit:
			k, ok = ui.KeyForDigit(d)
		case KeyOp:
			k, ok = ui.KeyForOp(op)
		default:
			k, ok = ui.KeyForKind(kind)
		}
		if ok {
			steps = append(steps, tapKey(k)...)
		}
	}

	for _, d := range []byte{'1', '2', '3'} {
		press(KeyDigit, d, opNone)
	}
	press(KeyOp, 0, opAdd)
	for _, d := range []byte{'4', '5'} {
		press(KeyDigit, d, opNone)
	}
	press(KeyEquals, 0, opNone)
	steps = append(steps, pause(500*time.Millisecond))

	press(KeyClear, 0, opNone)
	press(KeyDigit, '9', opNone)
	press(KeyOp, 0, opDiv)
	press(KeyDigit, '2', opNone)
	press(KeyEquals, 0, opNone)
	steps = append(steps, pause(600*time.Millisecond))

	// Settings menu: open, raise brightness twice, toggle backlight off and
	// back on, then close. The locked result must survive all of it.
	menuKey := func(kind KeyKind) Key {
		for _, k := range ui.MenuKeys {
			if k.Kind == kind {
				return k
			}
		}
		panic("demo: missing menu key")
	}
	steps = append(steps, tapKey(ui.HamburgerKey)...)
	steps = append(steps, tapKey(menuKey(KeyBrightnessUp))...)
	steps = append(steps, tapKey(menuKey(KeyBrightnessUp))...)
	steps = append(steps, tapKey(menuKey(KeyBacklightToggle))...)
	steps = append(steps, tapKey(menuKey(KeyBacklightToggle))...)
	steps = append(steps, tapKey(menuKey(KeyMenuClose))...)
	steps = append(steps, pause(500*time.Millisecond))

	// All of these land while the result is locked and must be ignored. The
	// log lines prove the events arrived; the final screen must still read
	// "9/2=" with the result 4.5.
	for _, d := range []byte{'8', '1', '0'} {
		press(KeyDigit, d, opNone)
	}
	press(KeyDigit, '.', opNone)
	press(KeyOp, 0, opAdd)
	press(KeyBackspace, 0, opNone)
	steps = append(steps, pause(700*time.Millisecond))

	return steps
}
