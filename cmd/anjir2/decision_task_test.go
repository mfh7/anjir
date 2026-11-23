package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// realDecisionTaskDeps is realDecisionDeps with the --task func wired the way
// cmdDecision wires it.
func realDecisionTaskDeps(repo string) decisionDeps {
	a := app.New(app.Opts{Herdr: failingHerdr{}})
	d := realDecisionDeps(repo)
	d.addOpenTask = a.AddOpenDecisionForTask
	return d
}

// newTaskWithStatus creates a task in the repository's ledger and sets its
// status, so a test has a stopped or a working task to name.
func newTaskWithStatus(t *testing.T, repo, status string) string {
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

// decisionsIn returns the repository's decisions, oldest first.
func decisionsIn(t *testing.T, repo string) []ledger.Decision {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	defer l.Close()
	ds, err := l.Decisions()
	if err != nil {
		t.Fatalf("Decisions: %v", err)
	}
	return ds
}

// settingIn reads one ledger setting.
func settingIn(t *testing.T, repo, key string) (string, bool) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	defer l.Close()
	v, ok, err := l.Setting(key)
	if err != nil {
		t.Fatalf("Setting %s: %v", key, err)
	}
	return v, ok
}

// TestDecisionAddOpenTask: --task with --open records the open decision as
// today and links it to the stopped task; every other shape is refused before
// anything is recorded.
func TestDecisionAddOpenTask(t *testing.T) {
	repo := t.TempDir()
	d := realDecisionTaskDeps(repo)
	stopped := newTaskWithStatus(t, repo, "stopped")
	working := newTaskWithStatus(t, repo, "working")
	if stopped != "T-1" || working != "T-2" {
		t.Fatalf("tasks = %q, %q; want T-1 and T-2", stopped, working)
	}

	out, err := runDecisionWith(t, d, "add", "Which port?", "--open", "--task", stopped)
	if err != nil || out != "recorded open decision D-1\nT-1 waits for D-1\n" {
		t.Fatalf("add --task = %q, %v; want the recorded and linked lines", out, err)
	}
	if ds := decisionsIn(t, repo); len(ds) != 1 || !ds[0].Open || ds[0].Question != "Which port?" {
		t.Fatalf("decisions = %+v; want one open question", ds)
	}
	if v, ok := settingIn(t, repo, "decision.task.D-1"); !ok || v != stopped {
		t.Fatalf("decision.task.D-1 = %q, %v; want %q", v, ok, stopped)
	}

	// The flag also works before the question.
	out, err = runDecisionWith(t, d, "add", "--task", stopped, "--open", "Which address?")
	if err != nil || out != "recorded open decision D-2\nT-1 waits for D-2\n" {
		t.Fatalf("add --task before the question = %q, %v", out, err)
	}
	if v, ok := settingIn(t, repo, "decision.task.D-2"); !ok || v != stopped {
		t.Fatalf("decision.task.D-2 = %q, %v; want %q", v, ok, stopped)
	}

	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{"answered form", []string{"add", "Q?", "A?", "--by", "user", "--task", stopped}, "--task needs --open"},
		{"not a task id", []string{"add", "Q?", "--open", "--task", "1"}, `"1" is not a task id like T-3`},
		{"empty task id", []string{"add", "Q?", "--open", "--task", ""}, `"" is not a task id like T-3`},
		{"unknown task", []string{"add", "Q?", "--open", "--task", "T-9"}, "--task T-9: unknown task"},
		{"not stopped", []string{"add", "Q?", "--open", "--task", working}, "--task T-2: the task is working, not stopped"},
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
	if ds := decisionsIn(t, repo); len(ds) != 2 {
		t.Errorf("decisions after the refusals = %+v; want the two linked ones", ds)
	}
	if _, ok := settingIn(t, repo, "decision.task.D-3"); ok {
		t.Error("decision.task.D-3 exists after a refusal; want no setting")
	}

	// Without --task the command is the one of today: no link is written.
	out, err = runDecisionWith(t, d, "add", "Plain?", "--open")
	if err != nil || out != "recorded open decision D-3\n" {
		t.Fatalf("add --open without --task = %q, %v", out, err)
	}
	if _, ok := settingIn(t, repo, "decision.task.D-3"); ok {
		t.Error("add --open without --task wrote a link; want no setting")
	}

	if !strings.Contains(usageDecisionAdd, "[--task T-n]") {
		t.Errorf("usageDecisionAdd lacks [--task T-n]: %s", usageDecisionAdd)
	}
	if want := `decision add "<question>" --open [--why "..."] [--task T-n]`; !strings.Contains(usage, want) {
		t.Errorf("usage lacks %q", want)
	}
}
