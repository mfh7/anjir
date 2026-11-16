package loop

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/seat"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// notifyRunRecord is one run of the notify command through the loop.
type notifyRunRecord struct {
	argv []string
	env  []string
}

// notifyLoop is a real Loop over a temp ledger and fake panes. The manager pane
// is blocked on a dialog; the command is cmd (empty leaves the notice off).
func notifyLoop(t *testing.T, cmd string, dryRun bool) (*Loop, *ledger.Ledger, *[]notifyRunRecord) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	if err := l.SetSetting("manager.pane", "p-manager"); err != nil {
		t.Fatal(err)
	}
	clock := &jobClock{now: time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)}
	obs := NewObserver(modelRuns{}, nil, nil, jobTasks{}, jobEvents{}, jobManager{pane: "p-manager"}, clock, 10*time.Minute)
	obs.seats = seat.New(seat.Config{
		Panes: &fakeSeatPanes{sessions: map[string]herdr.PaneSession{
			"p-manager": {Exists: true, Agent: "claude", Status: "blocked"},
		}, errs: map[string]error{}},
		Settings: l,
		Seats:    seat.DefaultSeats("manager", "manager.pane", "architect", "architect.pane"),
		Rows:     l,
		Manager:  jobManager{pane: "p-manager"},
	})
	var runs []notifyRunRecord
	obs.WithNotify(cmd, func(_ context.Context, argv, env []string) error {
		runs = append(runs, notifyRunRecord{argv: append([]string(nil), argv...), env: append([]string(nil), env...)})
		return nil
	})
	lp := &Loop{
		Observer: obs,
		Evaluate: func(watchdog.Input) []watchdog.Action { return nil },
		Executor: &Executor{Prompter: &fakePrompter{}, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: l, Manager: "p-manager", DryRun: dryRun},
		Clock:    clock,
	}
	return lp, l, &runs
}

// TestLoopTickRunsNotifyOnce is (k): one tick of the real loop with a blocked
// manager pane runs the command once, in dry-run as well (the mode rule), and a
// second tick while the pane stays blocked runs nothing more.
func TestLoopTickRunsNotifyOnce(t *testing.T) {
	for _, dryRun := range []bool{false, true} {
		lp, _, runs := notifyLoop(t, "notify-tool", dryRun)
		if err := lp.Tick(context.Background()); err != nil {
			t.Fatalf("Tick (dry-run %v): %v", dryRun, err)
		}
		if len(*runs) != 1 {
			t.Fatalf("dry-run %v: runs = %d, want 1", dryRun, len(*runs))
		}
		r := (*runs)[0]
		msg := "anjir2: manager waits for the user (dialog open)"
		if strings.Join(r.argv, "|") != "notify-tool|"+msg {
			t.Errorf("dry-run %v: argv = %q", dryRun, r.argv)
		}
		if len(r.env) != 2 || r.env[0] != "ANJIR2_NOTIFY_SEAT=manager" || r.env[1] != "ANJIR2_NOTIFY_MESSAGE="+msg {
			t.Errorf("dry-run %v: env = %q", dryRun, r.env)
		}
		if err := lp.Tick(context.Background()); err != nil {
			t.Fatalf("Tick 2 (dry-run %v): %v", dryRun, err)
		}
		if len(*runs) != 1 {
			t.Errorf("dry-run %v: runs after a second blocked tick = %d, want 1", dryRun, len(*runs))
		}
	}
}

// TestLoopWithoutNotifyCmdRunsNothing: an empty notify_cmd leaves a watchdog
// exactly as it was: no run and no event.
func TestLoopWithoutNotifyCmdRunsNothing(t *testing.T) {
	lp, l, runs := notifyLoop(t, "", false)
	if err := lp.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if len(*runs) != 0 {
		t.Errorf("runs = %d, want 0", len(*runs))
	}
	if lines, err := l.EventLines("watchdog", ""); err != nil || len(lines) != 0 {
		t.Errorf("watchdog events = %q, %v; want none", lines, err)
	}
}
