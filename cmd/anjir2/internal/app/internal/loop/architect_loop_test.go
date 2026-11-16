package loop

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
)

// loopArchitect is a scripted architect watcher for Loop tests.
type loopArchitect struct {
	calls int
	err   error
	order *[]string
}

func (a *loopArchitect) Tick(context.Context) error {
	a.calls++
	if a.order != nil {
		*a.order = append(*a.order, "architect")
	}
	return a.err
}

// TestLoopTickRunsArchitectInDryRun goes through Loop.Tick in dry-run mode: the
// executor only records, and the architect watcher is called after it and
// before the heartbeat.
func TestLoopTickRunsArchitectInDryRun(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	var order []string
	clock := &loopClock{now: now}
	architect := &loopArchitect{order: &order}
	l := &Loop{
		Observer: observerFunc(func(context.Context) (TickResult, error) {
			order = append(order, "observe")
			return TickResult{Input: watchdog.Input{Now: now}}, nil
		}),
		Evaluate: func(watchdog.Input) []watchdog.Action {
			order = append(order, "evaluate")
			return nil
		},
		Executor:   &loopExecutor{order: &order}, // dry run: records, acts on nothing
		Clock:      clock,
		Checkpoint: time.Hour,
		Heartbeat:  &loopHeartbeat{order: &order},
		Architect:  architect,
	}
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if architect.calls != 1 {
		t.Fatalf("architect Tick calls = %d, want 1", architect.calls)
	}
	want := []string{"observe", "evaluate", "apply", "architect", "heartbeat"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Errorf("order = %v, want %v", order, want)
	}
}

// TestLoopTickArchitectErrorAddsWarning: a failing watcher becomes a warning
// and never fails the tick.
func TestLoopTickArchitectErrorAddsWarning(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	l := &Loop{
		Observer: observerFunc(func(context.Context) (TickResult, error) {
			return TickResult{Input: watchdog.Input{Now: now}}, nil
		}),
		Evaluate:   func(watchdog.Input) []watchdog.Action { return nil },
		Executor:   &loopExecutor{},
		Clock:      &loopClock{now: now},
		Checkpoint: time.Hour,
		Architect:  &loopArchitect{err: errors.New("feed error")},
	}
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("Tick returned error: %v", err)
	}
	warnings := l.Warnings()
	if len(warnings) != 1 || !strings.Contains(warnings[0], "architect watcher: feed error") {
		t.Fatalf("warnings = %q, want one architect watcher warning", warnings)
	}
}
