package loop

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
)

// sweepTicker adapts a function to the Loop.Sweep interface.
type sweepTicker func(context.Context, time.Time) error

func (f sweepTicker) Tick(ctx context.Context, now time.Time) error { return f(ctx, now) }

// TestSweepErrorIsAWarningOfTheTick: the sweep stage receives the tick's now,
// its error is one warning and never fails the tick, and a nil Sweep ticks as
// before.
func TestSweepErrorIsAWarningOfTheTick(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	quiet := func() *Loop {
		return &Loop{
			Observer: observerFunc(func(context.Context) (TickResult, error) { return TickResult{}, nil }),
			Evaluate: func(watchdog.Input) []watchdog.Action { return nil },
			Clock:    &loopClock{now: now},
		}
	}

	var gotNow time.Time
	calls := 0
	l := quiet()
	l.Sweep = sweepTicker(func(_ context.Context, tickNow time.Time) error {
		calls++
		gotNow = tickNow
		return errors.New("boom")
	})
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v; a sweep error must not fail the tick", err)
	}
	if calls != 1 {
		t.Errorf("sweep calls = %d, want 1", calls)
	}
	if !gotNow.Equal(now) {
		t.Errorf("sweep now = %s, want %s", gotNow, now)
	}
	warnings := l.Warnings()
	if len(warnings) != 1 || warnings[0] != "scratch sweep: boom" {
		t.Errorf("warnings = %q, want [scratch sweep: boom]", warnings)
	}

	plain := quiet()
	if err := plain.Tick(context.Background()); err != nil {
		t.Fatalf("Tick with nil Sweep: %v", err)
	}
	if got := plain.Warnings(); len(got) != 0 {
		t.Errorf("warnings with nil Sweep = %q, want none", got)
	}
}
