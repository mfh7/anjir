package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// handTaskIn creates a task in status and returns its id.
func handTaskIn(t *testing.T, l *ledger.Ledger, status string) string {
	t.Helper()
	id, err := l.NewTask("a task", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.SetStatus(id, status); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	return id
}

// TestReportEndsHandRun: a reviewer report ends the task's running hand run as
// done, after the report is filed.
func TestReportEndsHandRun(t *testing.T) {
	a, _, repo := readyRepo(t)
	l := openLedger(t, repo)
	id := handTaskIn(t, l, "stopped")
	run, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "pane-hand", "")
	if err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}

	if err := a.ReportWithRole(repo, id, "reviewer", "the code looks right"); err != nil {
		t.Fatalf("ReportWithRole: %v", err)
	}
	runs, err := l.Runs(id)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %v, %v", runs, err)
	}
	if runs[0].ID != run || runs[0].Status != "done" || !runs[0].EndedAt.Valid {
		t.Fatalf("run = %+v, want the hand run ended done", runs[0])
	}
	if _, err := os.Stat(filepath.Join(repo, ".anjir2", "inbox", id)); err != nil {
		t.Fatalf("the report was not filed: %v", err)
	}
}

// TestCloseEndsHandRunsAndClosesPanes: close ends hand runs first, a done task
// stays done, and a herdr close error is one warning.
func TestCloseEndsHandRunsAndClosesPanes(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Dir(t.TempDir()))
	t.Run("stopped", func(t *testing.T) {
		repo := initRepo(t)
		l := openLedger(t, repo)
		id := handTaskIn(t, l, "stopped")
		if _, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "pane-hand", ""); err != nil {
			t.Fatalf("StartHandRun: %v", err)
		}
		f := &cleanFake{t: t, closeEr: map[string]error{}}
		var stderr bytes.Buffer
		a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &stderr})
		if err := a.Close(repo, id, "no longer needed"); err != nil {
			t.Fatalf("Close: %v", err)
		}
		runs, _ := l.Runs(id)
		if runs[0].Status != "closed" || !runs[0].EndedAt.Valid {
			t.Fatalf("run = %+v, want closed", runs[0])
		}
		if !containsString(f.closes, "pane-hand") {
			t.Fatalf("closes = %v, want pane-hand", f.closes)
		}
		task, _ := l.Task(id)
		if task.Status != "closed" {
			t.Fatalf("task status = %q, want closed", task.Status)
		}
	})

	t.Run("stopped with a cause", func(t *testing.T) {
		repo := initRepo(t)
		l := openLedger(t, repo)
		id := handTaskIn(t, l, "stopped")
		if _, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "pane-cause", ""); err != nil {
			t.Fatalf("StartHandRun: %v", err)
		}
		f := &cleanFake{t: t, closeEr: map[string]error{}}
		a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &bytes.Buffer{}})
		if err := a.CloseWithCause(repo, id, "scope", "out of scope"); err != nil {
			t.Fatalf("CloseWithCause: %v", err)
		}
		runs, _ := l.Runs(id)
		if runs[0].Status != "closed" || !containsString(f.closes, "pane-cause") {
			t.Fatalf("run = %+v, closes = %v; want closed and pane-cause", runs[0], f.closes)
		}
	})

	t.Run("done stays done", func(t *testing.T) {
		repo := initRepo(t)
		l := openLedger(t, repo)
		id := handTaskIn(t, l, "done")
		if _, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "pane-done", ""); err != nil {
			t.Fatalf("StartHandRun: %v", err)
		}
		f := &cleanFake{t: t, closeEr: map[string]error{}}
		var stderr bytes.Buffer
		a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &stderr})
		if err := a.Close(repo, id, "reason"); err != nil {
			t.Fatalf("Close: %v", err)
		}
		runs, _ := l.Runs(id)
		if runs[0].Status != "closed" || !containsString(f.closes, "pane-done") {
			t.Fatalf("run = %+v, closes = %v; want closed and pane-done", runs[0], f.closes)
		}
		task, _ := l.Task(id)
		if task.Status != "done" {
			t.Fatalf("task status = %q, want done", task.Status)
		}
		if want := id + " is done and stays done; ended 1 hand run(s)\n"; !strings.Contains(stderr.String(), want) {
			t.Fatalf("stderr = %q, want %q", stderr.String(), want)
		}
	})

	t.Run("close error is a warning", func(t *testing.T) {
		repo := initRepo(t)
		l := openLedger(t, repo)
		id := handTaskIn(t, l, "stopped")
		if _, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "pane-bad", ""); err != nil {
			t.Fatalf("StartHandRun: %v", err)
		}
		f := &cleanFake{t: t, closeEr: map[string]error{"pane-bad": errors.New("workspace gone")}}
		var stderr bytes.Buffer
		a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &stderr})
		if err := a.Close(repo, id, "reason"); err != nil {
			t.Fatalf("Close returned a herdr error: %v", err)
		}
		if !strings.Contains(stderr.String(), "warning") {
			t.Fatalf("stderr = %q, want one warning", stderr.String())
		}
	})
}

// TestCleanKeepsRunningHandRunPane: clean keeps the pane and the scratch folder
// of a task whose hand run still runs, and says so in one line.
func TestCleanKeepsRunningHandRunPane(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Dir(t.TempDir()))
	repo := initRepo(t)
	l := openLedger(t, repo)
	id := handTaskIn(t, l, "stopped")
	if _, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "pane-hand", ""); err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	dir, err := scratch.Create(repo, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scratch.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &cleanFake{t: t, closeEr: map[string]error{}}
	var stderr bytes.Buffer
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &stderr})

	n, err := a.Clean(context.Background(), repo, "")
	if err != nil {
		t.Fatalf("Clean: %v", err)
	}
	if n != 0 || len(f.closes) != 0 {
		t.Fatalf("closed = %d, closes = %v; want none", n, f.closes)
	}
	if _, err := os.Stat(filepath.Join(dir, "scratch.txt")); err != nil {
		t.Fatalf("the scratch folder of the running hand run was removed: %v", err)
	}
	if want := "kept pane pane-hand: hand run of code-reviewer still running (anjir2 close " + id + " ends it)\n"; !strings.Contains(stderr.String(), want) {
		t.Fatalf("stderr = %q, want %q", stderr.String(), want)
	}
}

// containsString reports whether values holds want.
func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

// TestSeatOpenRefusesWritingSeatBeforeLane: an unconfigured other writing seat
// still gets the W2 refusal, not a missing-lane error from the resolver.
func TestSeatOpenRefusesWritingSeatBeforeLane(t *testing.T) {
	a, _, repo := readyRepo(t)
	l := openLedger(t, repo)
	if _, err := l.NewTask("a task", "one-shot", "b"); err != nil {
		t.Fatal(err)
	}
	err := a.SeatOpen(context.Background(), repo, app.SeatOpenRequest{Task: "T-1", Seat: "doc-writer", PromptFile: "/nonexistent/prompt"})
	if err == nil || err.Error() != "only the task's own writer seat code-writer may be opened as a writer" {
		t.Fatalf("error = %v, want the W2 refusal", err)
	}
}

// TestWorkerReportEndsHandWriterRun: a worker report ends the task's running
// hand run of the writer seat as done, after the report is filed.
func TestWorkerReportEndsHandWriterRun(t *testing.T) {
	a, _, repo := readyRepo(t)
	l := openLedger(t, repo)
	id := handTaskIn(t, l, "stopped")
	encoded, err := json.Marshal(flow.Request{Title: "a task", Prompt: "work", Harness: "pi", Seat: "code-writer"})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetTaskRequest(id, string(encoded), t.TempDir()); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	run, err := l.StartHandRun(id, "code-writer", "pi", "m1", "pane-hand", "")
	if err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}

	if err := a.ReportWithRole(repo, id, "", "the hand writer is done"); err != nil {
		t.Fatalf("ReportWithRole: %v", err)
	}
	runs, err := l.Runs(id)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %v, %v", runs, err)
	}
	if runs[0].ID != run || runs[0].Status != "done" || !runs[0].EndedAt.Valid {
		t.Fatalf("run = %+v, want the hand writer run ended done", runs[0])
	}
}
