package main

import (
	"fmt"
	"sync"
	"time"
)

const (
	TouchDown = iota
	TouchMove
	TouchUp
)

type TouchEvent struct {
	Kind int
	X, Y int
}

// Input is the touch source. The device build reads the real panel; the
// scripted implementation lets --demo drive the whole pipeline without a finger.
type Input interface {
	Events() <-chan TouchEvent
	Name() string
	Describe() string
	Close() error
}

// RawLogger is implemented by inputs that can surface raw evdev events, which
// is what --mode touchlog uses to verify the driver and the coordinate mapping.
type RawLogger interface {
	SetRawLogger(func(typ, code uint16, val int32))
}

type scriptStep struct {
	Delay time.Duration
	Kind  int // a negative Kind is a pure pause, no event is emitted
	X, Y  int
}

type scriptInput struct {
	ch    chan TouchEvent
	done  chan struct{}
	once  sync.Once
	steps int
}

func newScriptInput(steps []scriptStep) *scriptInput {
	// Deliberately shallow: the producer must be paced by the consumer, or the
	// whole script lands in the buffer before the app is listening and the
	// real-time refresh path is never exercised.
	si := &scriptInput{ch: make(chan TouchEvent, 8), done: make(chan struct{})}
	si.steps = len(steps)
	go func() {
		defer close(si.ch)
		for _, st := range steps {
			if st.Delay > 0 {
				select {
				case <-time.After(st.Delay):
				case <-si.done:
					return
				}
			}
			if st.Kind < 0 {
				continue // pure pause
			}
			select {
			case si.ch <- TouchEvent{Kind: st.Kind, X: st.X, Y: st.Y}:
			case <-si.done:
				return
			}
		}
	}()
	return si
}

func (s *scriptInput) Events() <-chan TouchEvent { return s.ch }
func (s *scriptInput) Name() string              { return "scripted" }
func (s *scriptInput) Describe() string {
	return fmt.Sprintf("scripted input, %d steps (no hardware touch)", s.steps)
}
func (s *scriptInput) Close() error {
	s.once.Do(func() { close(s.done) })
	return nil
}

// pause returns a step that only waits.
func pause(d time.Duration) scriptStep { return scriptStep{Delay: d, Kind: -1} }

// tapSteps presses and releases a single point.
func tapSteps(x, y int, hold time.Duration) []scriptStep {
	return []scriptStep{
		{Delay: 0, Kind: TouchDown, X: x, Y: y},
		{Delay: hold, Kind: TouchUp, X: x, Y: y},
	}
}

// pathSteps drags a finger along pts.
func pathSteps(pts [][2]int, perStep time.Duration) []scriptStep {
	var out []scriptStep
	for i, p := range pts {
		kind := TouchMove
		if i == 0 {
			kind = TouchDown
		}
		out = append(out, scriptStep{Delay: perStep, Kind: kind, X: p[0], Y: p[1]})
	}
	last := pts[len(pts)-1]
	return append(out, scriptStep{Delay: perStep, Kind: TouchUp, X: last[0], Y: last[1]})
}
