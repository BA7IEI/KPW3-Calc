#!/bin/sh
# KUAL entry point for KPW3 Calculator.
# Installed as /mnt/us/extensions/kpw3-calc/launch.sh
#
# The app owns the whole panel while it runs, so it is started in the
# background: KUAL's shell returns immediately and the app switches the
# foreground to the shelf by itself before it starts painting.

BASE=/mnt/us/extensions/kpw3-calc
DATA="$BASE/data"
APP="$BASE/kpw3-calc"
PIDFILE="$DATA/app.pid"
LOG="$DATA/launch.out"

PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:$PATH"
export PATH

mkdir -p "$DATA" 2>/dev/null

alive() {
  [ -f "$1" ] && kill -0 "$(cat "$1")" 2>/dev/null
}

case "$1" in
  start)
    if alive "$PIDFILE"; then
      echo "kpw3-calc already running (pid $(cat "$PIDFILE"))"
      exit 0
    fi
    if [ ! -x "$APP" ]; then
      echo "missing $APP - copy the whole extension folder" >&2
      exit 1
    fi
    # The app grabs the touch device and paints the framebuffer. With the UI
    # stack down there would be nothing left to click, so refuse early.
    if ! status framework 2>/dev/null | grep -q running; then
      echo "framework is not running; recover it first:  start framework" >&2
      exit 1
    fi
    # A previous crash may have left our picture on screen. Put the old one
    # back before taking a new snapshot, otherwise the "restore" target would
    # be our own calculator.
    "$APP" -mode restore >> "$LOG" 2>&1
    rm -f "$DATA/started"
    # Ignore SIGHUP so the app survives KUAL closing this shell.
    trap '' HUP
    "$APP" >> "$LOG" 2>&1 < /dev/null &
    echo $! > "$PIDFILE"
    # Wait until the app says it owns the panel. If it never does it must not
    # be left running: it holds the touch device, so "running but not on
    # screen" means a screen nobody can click.
    i=0
    while [ "$i" -lt 20 ]; do
      sleep 1
      i=$((i + 1))
      if ! alive "$PIDFILE"; then
        echo "kpw3-calc exited during startup; see $LOG" >&2
        rm -f "$PIDFILE"
        exit 1
      fi
      if [ -f "$DATA/started" ]; then
        echo "kpw3-calc started (pid $(cat "$PIDFILE"))"
        exit 0
      fi
    done
    echo "kpw3-calc did not take the screen within 20s, stopping it; see $LOG" >&2
    kill "$(cat "$PIDFILE")" 2>/dev/null
    sleep 2
    alive "$PIDFILE" && kill -9 "$(cat "$PIDFILE")" 2>/dev/null
    rm -f "$PIDFILE"
    "$APP" -mode restore >> "$LOG" 2>&1
    lipc-set-prop -i com.lab126.powerd preventScreenSaver 0 >/dev/null 2>&1
    exit 1
    ;;

  stop)
    if alive "$PIDFILE"; then
      # SIGTERM makes the app restore the screen and return to the shelf.
      kill "$(cat "$PIDFILE")" 2>/dev/null
      i=0
      while alive "$PIDFILE" && [ "$i" -lt 12 ]; do
        sleep 1
        i=$((i + 1))
      done
      alive "$PIDFILE" && kill -9 "$(cat "$PIDFILE")" 2>/dev/null
    fi
    rm -f "$PIDFILE"
    # No-op after a clean stop; repairs the screen after a kill -9.
    "$APP" -mode restore >> "$LOG" 2>&1
    lipc-set-prop -i com.lab126.powerd preventScreenSaver 0 >/dev/null 2>&1
    echo "kpw3-calc stopped"
    ;;

  status)
    if alive "$PIDFILE"; then
      echo "kpw3-calc running (pid $(cat "$PIDFILE"))"
      [ -f "$DATA/started" ] && echo "  panel: owned" || echo "  panel: NOT owned yet"
    else
      echo "kpw3-calc not running"
    fi
    echo "framework: $(status framework 2>/dev/null)"
    [ -f "$DATA/dirty" ] && echo "dirty marker present (screen was not restored cleanly)"
    [ -f "$DATA/app.log" ] && echo "--- last log lines ---" && tail -n 12 "$DATA/app.log"
    ;;

  demo)
    "$APP" -mode demo
    ;;

  selftest)
    "$APP" -mode selftest
    ;;

  probe)
    "$APP" -mode probe
    ;;

  touchlog)
    "$APP" -mode touchlog -seconds "${2:-20}"
    ;;

  snapcheck)
    # Is the shelf really finished drawing, and does the strip appmgrd never
    # repaints look like chrome? Prints the numbers behind the exit decision.
    "$APP" -mode snapcheck -dump "$DATA/snapcheck.raw"
    ;;

  *)
    echo "usage: $0 {start|stop|status|demo|selftest|probe|touchlog [seconds]|snapcheck}" >&2
    exit 2
    ;;
esac
