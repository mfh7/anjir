package app

import (
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// keepManagerPane stores old-pane as the manager pane before a run.
func keepManagerPane(t *testing.T) func(*ledger.Ledger) {
	return func(l *ledger.Ledger) {
		if err := l.SetSetting(managerPaneKey, "old-pane"); err != nil {
			t.Fatalf("SetSetting: %v", err)
		}
	}
}

// managerPane reads the stored manager pane of repo.
func managerPane(t *testing.T, repo string) string {
	t.Helper()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	got, _, err := l.Setting(managerPaneKey)
	if err != nil {
		t.Fatalf("Setting: %v", err)
	}
	return got
}

// taskStatus reads the status of task id in repo.
func taskStatus(t *testing.T, repo, id string) string {
	t.Helper()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task %s: %v", id, err)
	}
	return task.Status
}

// TestRunBriefOnlySkipsOKAndManagerPane: a brief-only run of a brief that no
// architect OK names starts (it is the review before that OK) and leaves the
// stored manager pane alone, since brief check --review runs from another
// seat's pane; a real run of the same brief keeps both gates.
func TestRunBriefOnlySkipsOKAndManagerPane(t *testing.T) {
	t.Run("brief-only starts without an OK", func(t *testing.T) {
		a, repo, stderr, ran := briefSetup(t, Opts{}, "arch:pane", keepManagerPane(t))
		t.Setenv("HERDR_PANE_ID", "new-pane")
		id, err := a.Run(context.Background(), repo, flow.Request{Title: "Brief", Prompt: briefTask, BriefOnly: true})
		if err != nil || id == "" {
			t.Fatalf("brief-only Run = %q, %v; want a task id", id, err)
		}
		if got := taskStatus(t, repo, id); got != "closed" {
			t.Errorf("status = %q, want closed (round skipped, no writer)", got)
		}
		if *ran {
			t.Error("brief-only run started a worker")
		}
		if strings.Contains(stderr.String(), "architect OK") {
			t.Errorf("stderr = %q, want no OK line", stderr.String())
		}
		if got := managerPane(t, repo); got != "old-pane" {
			t.Errorf("manager.pane = %q, want old-pane kept", got)
		}
	})
	t.Run("the same brief without brief-only is refused", func(t *testing.T) {
		a, repo, _, ran := briefSetup(t, Opts{}, "arch:pane", keepManagerPane(t))
		t.Setenv("HERDR_PANE_ID", "new-pane")
		id, err := a.Run(context.Background(), repo, flow.Request{Title: "Brief", Prompt: briefTask})
		if err == nil || err.Error() != briefRefusal(briefTask) {
			t.Fatalf("Run error = %v, want %q", err, briefRefusal(briefTask))
		}
		if id != "" || taskCount(t, repo) != 0 || *ran {
			t.Errorf("refused run left id %q, %d tasks, ran %v", id, taskCount(t, repo), *ran)
		}
	})
	t.Run("a real run stores the manager pane", func(t *testing.T) {
		file, _ := briefSHAs(briefTask)
		a, repo, _, _ := briefSetup(t, Opts{}, "arch:pane", func(l *ledger.Ledger) {
			keepManagerPane(t)(l)
			addBriefOK(t, l, file[:8])
		})
		t.Setenv("HERDR_PANE_ID", "new-pane")
		if _, err := a.Run(context.Background(), repo, flow.Request{Title: "Brief", Prompt: briefTask}); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if got := managerPane(t, repo); got != "new-pane" {
			t.Errorf("manager.pane = %q, want new-pane", got)
		}
	})
}
