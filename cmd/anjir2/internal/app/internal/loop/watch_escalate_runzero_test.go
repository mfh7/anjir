package loop

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// newRunZeroTask opens a real ledger with one task for the RunID 0 episode
// tests: the manager and question rows belong to the task, not to a run.
func newRunZeroTask(t *testing.T) (*ledger.Ledger, string) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	task, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	return l, task
}

// runEscalate executes one action and returns how many notifies the executor
// made so far.
func runEscalate(t *testing.T, exec *Executor, notifier *fakeNotifier, action watchdog.Action) int {
	t.Helper()
	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute %q: %v", action.Reason, err)
	}
	return len(notifier.notifies)
}

// TestReviewRunZeroAfterMarkedProgress is the reviewer's reproduction: an
// escalate of RunID 0, then a checkpoint row that carries another run's marker,
// then the identical escalate again. The marked row is progress of the task, so
// the second escalate is a new episode and notifies again.
func TestReviewRunZeroAfterMarkedProgress(t *testing.T) {
	l, task := newRunZeroTask(t)
	exec, notifier := newEscalateExecutor(l)
	action := watchdog.Action{
		Kind:   "escalate",
		Task:   task,
		Pane:   "w8:p5",
		Reason: "no output after resume and model switch",
	}

	if got := runEscalate(t, exec, notifier, action); got != 1 {
		t.Fatalf("notifies after the first escalate = %d, want 1", got)
	}
	if err := l.AddEvent(task, "watchdog", "checkpoint w8:p5: progressed [run:42]"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if got := runEscalate(t, exec, notifier, action); got != 2 {
		t.Fatalf("notifies after a marked non-escalate row of another run = %d, want 2: the row ends the RunID 0 episode", got)
	}
	if got := len(escalateRows(t, l, task)); got != 2 {
		t.Fatalf("escalate rows = %d, want 2", got)
	}
}

// TestRunZeroEpisodeEndsOnAnyRow proves the manager row and the question row
// (RunID 0) start a new episode after ANY non-escalate row of the task, whatever
// run marker that row carries.
func TestRunZeroEpisodeEndsOnAnyRow(t *testing.T) {
	cases := []struct {
		name   string
		action func(task string) watchdog.Action
	}{
		{"manager row", func(task string) watchdog.Action {
			return watchdog.Action{Kind: "escalate", Task: task, Reason: "manager idle with open tasks after 3 nudges"}
		}},
		{"question row", func(task string) watchdog.Action {
			return watchdog.Action{Kind: "escalate", Task: task, Pane: "w8:p5", Reason: "question w8:p5: use the staging database?"}
		}},
	}
	boundaries := []string{
		"checkpoint w8:p5: progressed [run:42]",
		"report T-52 filed [run:7]",
		"decide w8:p5: answered [fp:12] [run:9]",
	}
	for _, tc := range cases {
		for _, boundary := range boundaries {
			t.Run(tc.name+"/"+boundary, func(t *testing.T) {
				l, task := newRunZeroTask(t)
				exec, notifier := newEscalateExecutor(l)
				action := tc.action(task)

				if got := runEscalate(t, exec, notifier, action); got != 1 {
					t.Fatalf("notifies after the first escalate = %d, want 1", got)
				}
				if err := l.AddEvent(task, "watchdog", boundary); err != nil {
					t.Fatalf("AddEvent: %v", err)
				}
				if got := runEscalate(t, exec, notifier, action); got != 2 {
					t.Fatalf("notifies after %q = %d, want 2: the row ends the RunID 0 episode", boundary, got)
				}
			})
		}
	}
}

// TestDuplicateEscalateRunZeroBoundary proves at the dedupe level that every
// non-escalate row of the task ends a RunID 0 episode, including a row marked
// with another run.
func TestDuplicateEscalateRunZeroBoundary(t *testing.T) {
	want := "T-1 manager: needs the user"
	escalate := ledger.Event{ID: 1, Kind: "escalate", Line: want}

	for _, row := range []string{
		"checkpoint w8:p5: progressed [run:42]",
		"report T-52 filed [run:7]",
		"decide w8:p5: answered [fp:12] [run:9]",
	} {
		events := []ledger.Event{escalate, {ID: 2, Kind: "watchdog", Line: row}}
		if duplicateEscalate(events, 0, want) {
			t.Errorf("%q must end the RunID 0 episode", row)
		}
	}
}

// TestDuplicateEscalatePerRunUnchanged pins the RunID > 0 rule: the progress of
// another run never opens a new episode for run 42, while run 42's own progress
// does.
func TestDuplicateEscalatePerRunUnchanged(t *testing.T) {
	run42 := "T-1 w8:p5: no output [run:42]"
	escalate := ledger.Event{ID: 1, Kind: "escalate", Line: run42}

	other := []ledger.Event{escalate, {ID: 2, Kind: "watchdog", Line: "checkpoint w8:p5: progressed [run:7]"}}
	if !duplicateEscalate(other, 42, run42) {
		t.Errorf("the progress of run 7 must not end the episode of run 42")
	}
	own := []ledger.Event{escalate, {ID: 2, Kind: "watchdog", Line: "checkpoint w8:p5: progressed [run:42]"}}
	if duplicateEscalate(own, 42, run42) {
		t.Errorf("run 42 after its own progress must escalate again")
	}
}
