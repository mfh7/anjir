package loop

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
)

// warnLoop builds a quiet loop with a warning sink that records every line.
func warnLoop(quiet observerFunc, now time.Time, lines *[]string) *Loop {
	l := &Loop{
		Observer: quiet,
		Evaluate: func(watchdog.Input) []watchdog.Action { return nil },
		Clock:    &loopClock{now: now},
		Warn:     func(s string) { *lines = append(*lines, s) },
	}
	return l
}

// TestLoopWarnLastingIsWrittenOnce: a warning present on three ticks gives one
// line.
func TestLoopWarnLastingIsWrittenOnce(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	const warning = "lasting warning"
	var lines []string
	l := warnLoop(observerFunc(func(context.Context) (TickResult, error) {
		return TickResult{Warnings: []string{warning}}, nil
	}), now, &lines)
	for i := 0; i < 3; i++ {
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("tick %d: %v", i+1, err)
		}
	}
	if len(lines) != 1 || lines[0] != warning {
		t.Fatalf("warn lines = %q, want one %q", lines, warning)
	}
}

// TestLoopWarnReturningIsWrittenAgain: a warning that leaves for one tick and
// comes back gives a second line.
func TestLoopWarnReturningIsWrittenAgain(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	const warning = "returning warning"
	var lines []string
	call := 0
	l := warnLoop(observerFunc(func(context.Context) (TickResult, error) {
		call++
		if call == 2 {
			return TickResult{}, nil
		}
		return TickResult{Warnings: []string{warning}}, nil
	}), now, &lines)
	for i := 0; i < 3; i++ {
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("tick %d: %v", i+1, err)
		}
	}
	if len(lines) != 2 || lines[0] != warning || lines[1] != warning {
		t.Fatalf("warn lines = %q, want two %q", lines, warning)
	}
}

// TestLoopWarnTwoInOneTick: the same text twice in one tick gives one line, a
// different warning of a later stage gives another, in order, and the sink may
// read Warnings without a deadlock.
func TestLoopWarnTwoInOneTick(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	const repeated = "repeated warning"
	var lines []string
	var l *Loop
	l = &Loop{
		Observer: observerFunc(func(context.Context) (TickResult, error) {
			return TickResult{Warnings: []string{repeated, repeated}}, nil
		}),
		Evaluate: func(watchdog.Input) []watchdog.Action { return nil },
		Clock:    &loopClock{now: now},
		Sweep: sweepTicker(func(context.Context, time.Time) error {
			return errors.New("boom")
		}),
		Warn: func(s string) {
			_ = l.Warnings()
			lines = append(lines, s)
		},
	}
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	want := []string{repeated, "scratch sweep: boom"}
	if len(lines) != len(want) || lines[0] != want[0] || lines[1] != want[1] {
		t.Fatalf("warn lines = %q, want %q", lines, want)
	}
}

// TestLoopWarnFailedTick: through tickOnce, a failing sweep writes its line,
// an observer error written on two ticks writes one line, and the sweep line
// is written again when a later tick reaches it.
func TestLoopWarnFailedTick(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	var lines []string
	call := 0
	l := &Loop{
		Observer: observerFunc(func(context.Context) (TickResult, error) {
			call++
			if call == 2 || call == 3 {
				return TickResult{}, errors.New("observer down")
			}
			return TickResult{}, nil
		}),
		Evaluate: func(watchdog.Input) []watchdog.Action { return nil },
		Clock:    &loopClock{now: now},
		Sweep: sweepTicker(func(context.Context, time.Time) error {
			return errors.New("boom")
		}),
		Warn: func(s string) { lines = append(lines, s) },
	}
	l.init()
	for i := 0; i < 4; i++ {
		if err := l.tickOnce(context.Background()); err != nil {
			t.Fatalf("tick %d: %v", i+1, err)
		}
	}
	want := []string{"scratch sweep: boom", "observe: observer down", "scratch sweep: boom"}
	if len(lines) != len(want) {
		t.Fatalf("warn lines = %q, want %q", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("warn lines = %q, want %q", lines, want)
		}
	}
}

// TestLoopWarnBetweenTicks: a warning of the start notice survives the first
// tick replacing Warnings, a warning added after a tick is written, and the
// same text on the next tick writes nothing.
func TestLoopWarnBetweenTicks(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	var lines []string
	obsWarnings := []string(nil)
	l := &Loop{
		Observer: observerFunc(func(context.Context) (TickResult, error) {
			return TickResult{Warnings: obsWarnings}, nil
		}),
		Evaluate: func(watchdog.Input) []watchdog.Action { return nil },
		Clock:    &loopClock{now: now},
		Heartbeat: &loopHeartbeat{
			getErr: errors.New("read failed"),
		},
		Warn: func(s string) { lines = append(lines, s) },
	}
	l.init()
	l.gapNotice(context.Background())
	if len(lines) != 1 || lines[0] != "heartbeat: read failed" {
		t.Fatalf("warn lines after gapNotice = %q, want [heartbeat: read failed]", lines)
	}
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("first Tick: %v", err)
	}
	for _, w := range l.Warnings() {
		if w == "heartbeat: read failed" {
			t.Fatalf("Warnings still holds the start notice: %q", l.Warnings())
		}
	}
	l.addWarning("after tick")
	if len(lines) != 2 || lines[1] != "after tick" {
		t.Fatalf("warn lines after addWarning = %q, want the new line", lines)
	}
	obsWarnings = []string{"after tick"}
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("second Tick: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("warn lines = %q, want no line on the next tick", lines)
	}
}

// TestLoopWarnWithoutFunction: a nil Warn is safe and Warnings still returns
// the warnings of the last tick.
func TestLoopWarnWithoutFunction(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	steps := [][]string{{"first warning"}, {"second warning"}}
	call := 0
	l := &Loop{
		Observer: observerFunc(func(context.Context) (TickResult, error) {
			w := steps[call]
			call++
			return TickResult{Warnings: w}, nil
		}),
		Evaluate: func(watchdog.Input) []watchdog.Action { return nil },
		Clock:    &loopClock{now: now},
	}
	for i, want := range [][]string{{"first warning"}, {"second warning"}} {
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("tick %d: %v", i+1, err)
		}
		got := l.Warnings()
		if len(got) != 1 || got[0] != want[0] {
			t.Fatalf("tick %d warnings = %q, want %q", i+1, got, want)
		}
	}
}
