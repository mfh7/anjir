package app_test

import (
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// appTaskWithStatus creates a task in the repository's ledger and sets its
// status.
func appTaskWithStatus(t *testing.T, repo, status string) string {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	defer l.Close()
	id, err := l.NewTask("A task", "reviewed", "")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.SetStatus(id, status); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	return id
}

// TestAddOpenDecisionForTask: a stopped task gets the open decision and the
// link, a second open question for the same task gets its own key, and an
// unknown or unfinished task is refused with its own text and writes nothing.
func TestAddOpenDecisionForTask(t *testing.T) {
	repo := t.TempDir()
	a := app.New(app.Opts{HerdrBin: noRealHerdr})
	stopped := appTaskWithStatus(t, repo, "stopped")
	open := appTaskWithStatus(t, repo, "open")
	working := appTaskWithStatus(t, repo, "working")
	done := appTaskWithStatus(t, repo, "done")

	id, err := a.AddOpenDecisionForTask(repo, "Which port?", "for serve", stopped)
	if err != nil || id != 1 {
		t.Fatalf("AddOpenDecisionForTask = %d, %v; want D-1", id, err)
	}
	ds := decisionsOf(t, repo)
	if len(ds) != 1 || !ds[0].Open || ds[0].Question != "Which port?" || ds[0].Why != "for serve" {
		t.Fatalf("decisions = %+v; want one open question with its why", ds)
	}
	if v, ok := settingOfRepo(t, repo, "decision.task.D-1"); !ok || v != stopped {
		t.Fatalf("decision.task.D-1 = %q, %v; want %q", v, ok, stopped)
	}

	// One task may link several open questions: each has its own key.
	id, err = a.AddOpenDecisionForTask(repo, "And the address?", "", stopped)
	if err != nil || id != 2 {
		t.Fatalf("second AddOpenDecisionForTask = %d, %v; want D-2", id, err)
	}
	if v, ok := settingOfRepo(t, repo, "decision.task.D-2"); !ok || v != stopped {
		t.Fatalf("decision.task.D-2 = %q, %v; want %q", v, ok, stopped)
	}

	for _, tt := range []struct {
		name string
		task string
		want string
	}{
		{"unknown", "T-9", "--task T-9: unknown task"},
		{"open", open, "--task T-2: the task is open, not stopped"},
		{"working", working, "--task T-3: the task is working, not stopped"},
		{"done", done, "--task T-4: the task is done, not stopped"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := a.AddOpenDecisionForTask(repo, "Refused?", "", tt.task)
			if err == nil || err.Error() != tt.want {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
	if ds := decisionsOf(t, repo); len(ds) != 2 {
		t.Errorf("decisions after the refusals = %+v; want the two linked ones", ds)
	}
	if _, ok := settingOfRepo(t, repo, "decision.task.D-3"); ok {
		t.Error("decision.task.D-3 exists after a refusal; want no setting")
	}
}
