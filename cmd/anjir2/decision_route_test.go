package main

import (
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// eventsOf returns the events of one task in the repository's ledger.
func eventsOf(t *testing.T, repo, task string) []ledger.Event {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	defer l.Close()
	evs, err := l.Events(task)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	return evs
}

// TestDecisionAddRouteTask: an answered decision with --task records the
// decision and one route event on the stopped task, its answer on one line;
// every refused shape records nothing.
func TestDecisionAddRouteTask(t *testing.T) {
	repo := t.TempDir()
	d := realDecisionTaskDeps(repo)
	d.addTask = app.New(app.Opts{}).AddDecisionForTask
	stopped := newTaskWithStatus(t, repo, "stopped")
	working := newTaskWithStatus(t, repo, "working")

	out, err := runDecisionWith(t, d, "add", "Route of T-1?", "continue after\nT-9", "--by", "architect", "--task", stopped)
	if err != nil || out != "recorded decision D-1\nT-1 routed by D-1\nthe manager is not told of D-1: send it with anjir2 say --to manager --from architect \"<text>\"\n" {
		t.Fatalf("add --task = %q, %v; want the recorded and routed lines", out, err)
	}
	if ds := decisionsIn(t, repo); len(ds) != 1 || ds[0].Open || ds[0].Answer != "continue after\nT-9" || ds[0].DecidedBy != "architect" {
		t.Fatalf("decisions = %+v; want one answered decision kept verbatim", ds)
	}
	evs := eventsOf(t, repo, stopped)
	if len(evs) == 0 || evs[len(evs)-1].Kind != "route" || evs[len(evs)-1].Line != "D-1: continue after T-9" {
		t.Fatalf("events of T-1 = %+v; want a newest route event 'D-1: continue after T-9'", evs)
	}

	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{"not a task id", []string{"add", "Q?", "A?", "--by", "user", "--task", "1"}, `"1" is not a task id like T-3`},
		{"unknown task", []string{"add", "Q?", "A?", "--by", "user", "--task", "T-9"}, "--task T-9: unknown task"},
		{"not stopped", []string{"add", "Q?", "A?", "--by", "user", "--task", working}, "--task T-2: the task is working, not stopped"},
		{"no answer", []string{"add", "Q?", "--by", "user", "--task", stopped}, usageDecisionAdd},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runDecisionWith(t, d, tt.args...)
			if err == nil || err.Error() != tt.want {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
			if out != "" {
				t.Errorf("printed %q on a refusal; want nothing", out)
			}
		})
	}
	if ds := decisionsIn(t, repo); len(ds) != 1 {
		t.Errorf("decisions after the refusals = %+v; want only D-1", ds)
	}
	if evs := eventsOf(t, repo, working); len(evs) != 0 {
		t.Errorf("events of the working task = %+v; want none", evs)
	}

	// Without --task the answered form is the one of today: no event.
	if out, err := runDecisionWith(t, d, "add", "Plain?", "yes", "--by", "user"); err != nil || out != "recorded decision D-2\n" {
		t.Fatalf("add without --task = %q, %v", out, err)
	}
	if evs := eventsOf(t, repo, stopped); len(evs) != 1 {
		t.Errorf("events of T-1 after a plain add = %d, want still 1", len(evs))
	}
}
