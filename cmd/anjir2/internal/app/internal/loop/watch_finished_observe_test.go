package loop_test

import (
	"errors"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
)

// TestObserverFillsFinishedFields: the observer passes the newest finished task
// and the nudged-after id to the watchdog input, with an idle manager and no
// open task.
func TestObserverFillsFinishedFields(t *testing.T) {
	now := time.Date(2026, 11, 12, 14, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	f.manager.configured = true
	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.tasks.newest = "T-5"
	f.tasks.nudged = "T-4"

	res := f.tick(t)
	if res.NewestFinished != "T-5" {
		t.Errorf("NewestFinished = %q, want T-5", res.NewestFinished)
	}
	if res.NudgedAfter != "T-4" {
		t.Errorf("NudgedAfter = %q, want T-4", res.NudgedAfter)
	}
}

// TestObserverFinishedFailsClosed: a failed read of the newest finished task or
// of the nudged-after setting, or a failed open-task count, leaves the newest
// finished id empty, so row (f) with no open task cannot nudge on a guess.
func TestObserverFinishedFailsClosed(t *testing.T) {
	now := time.Date(2026, 11, 12, 14, 0, 0, 0, time.UTC)
	boom := errors.New("ledger down")
	tests := []struct {
		name   string
		mutate func(f *observerFixture)
	}{
		{"newest finished read fails", func(f *observerFixture) { f.tasks.newErr = boom }},
		{"nudged-after read fails", func(f *observerFixture) { f.tasks.nudgErr = boom }},
		{"open-task count fails", func(f *observerFixture) { f.tasks.err = boom }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newObserverFixture(t, now)
			f.manager.configured = true
			f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
			f.tasks.newest = "T-5"
			f.tasks.nudged = "T-4"
			tt.mutate(f)

			res := f.tick(t)
			if res.NewestFinished != "" {
				t.Errorf("NewestFinished = %q, want \"\" (fail closed)", res.NewestFinished)
			}
			if len(res.Warnings) == 0 {
				t.Errorf("want a warning for the failed read")
			}
		})
	}
}
