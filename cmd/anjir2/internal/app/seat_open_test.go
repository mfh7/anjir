package app_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/handseat"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/gitx"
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

// reviewTreeAt adds a real review worktree of a done task and returns it with
// its branch and landed sha.
func reviewTreeAt(t *testing.T, repo string, l *ledger.Ledger, id string) (string, string, string) {
	t.Helper()
	worktree := filepath.Join(t.TempDir(), "review-"+id)
	branch := handseat.ReviewBranch(id)
	sha := git(t, repo, "rev-parse", "HEAD")
	if err := gitx.AddLandWorktree(repo, worktree, branch, sha); err != nil {
		t.Fatalf("AddLandWorktree: %v", err)
	}
	if err := l.SetTaskRequest(id, "{}", worktree); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	return worktree, branch, sha
}

// reviewEvent records the review worktree dispatch line.
func reviewEvent(t *testing.T, l *ledger.Ledger, id, worktree, sha string) {
	t.Helper()
	line := handseat.ReviewTreeEventPrefix + worktree + " at " + sha + " (base " + sha + "^)"
	if err := l.AddEvent(id, "dispatch", line); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
}

// TestHandRunEndRemovesReviewWorktree: a report ends the hand run and removes
// the review worktree only when the dispatch event exists and the task is done.
func TestHandRunEndRemovesReviewWorktree(t *testing.T) {
	for _, tc := range []struct {
		name  string
		event bool
	}{
		{"with event", true},
		{"no event", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _, repo := readyRepo(t)
			l := openLedger(t, repo)
			id := handTaskIn(t, l, "done")
			worktree, branch, sha := reviewTreeAt(t, repo, l, id)
			if tc.event {
				reviewEvent(t, l, id, worktree, sha)
			}
			if _, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "pane-hand", ""); err != nil {
				t.Fatalf("StartHandRun: %v", err)
			}
			var stderr bytes.Buffer
			a = app.New(app.Opts{Herdr: &cleanFake{t: t, closeEr: map[string]error{}}, HerdrBin: noRealHerdr, Stderr: &stderr})
			if err := a.ReportWithRole(repo, id, "reviewer", "the review is done"); err != nil {
				t.Fatalf("ReportWithRole: %v", err)
			}
			_, statErr := os.Stat(worktree)
			branchGone := gitFails(t, repo, "rev-parse", "--verify", "refs/heads/"+branch)
			if tc.event {
				if !os.IsNotExist(statErr) {
					t.Fatalf("the review worktree %s still exists", worktree)
				}
				if !branchGone {
					t.Fatalf("the review branch %s still exists", branch)
				}
				return
			}
			if statErr != nil {
				t.Fatalf("the review worktree was removed with no event: %v", statErr)
			}
			if branchGone {
				t.Fatalf("the review branch was removed with no event")
			}
		})
	}
}

// startSecondHandRun inserts a running hand run directly: StartHandRun refuses
// a second running run, and K4 needs two hand reviewers on one task.
func startSecondHandRun(t *testing.T, repo, task, role string) int64 {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	res, err := db.Exec(`INSERT INTO runs (task, role, harness, model, pane, status, started_at, origin) VALUES (?, ?, 'pi', 'm1', 'pane-second', 'running', ?, 'hand')`,
		task, role, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// TestHandRunEndKeepsTreeWhileOtherRunRuns: the first reviewer's end leaves the
// review worktree; the last reviewer's report removes it.
func TestHandRunEndKeepsTreeWhileOtherRunRuns(t *testing.T) {
	_, _, repo := readyRepo(t)
	l := openLedger(t, repo)
	id := handTaskIn(t, l, "done")
	worktree, branch, sha := reviewTreeAt(t, repo, l, id)
	reviewEvent(t, l, id, worktree, sha)
	if _, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "pane-hand", ""); err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	startSecondHandRun(t, repo, id, "code-reviewer")
	var stderr bytes.Buffer
	a := app.New(app.Opts{Herdr: &cleanFake{t: t, closeEr: map[string]error{}}, HerdrBin: noRealHerdr, Stderr: &stderr})
	if err := a.ReportWithRole(repo, id, "reviewer", "the first review is done"); err != nil {
		t.Fatalf("ReportWithRole: %v", err)
	}
	if _, err := os.Stat(worktree); err != nil {
		t.Fatalf("the review worktree was removed while another run runs: %v", err)
	}
	if gitFails(t, repo, "rev-parse", "--verify", "refs/heads/"+branch) {
		t.Fatalf("the review branch was removed while another run runs")
	}
	if !strings.Contains(stderr.String(), "leaving it") {
		t.Fatalf("stderr = %q, want the leaving notice", stderr.String())
	}
	if err := a.ReportWithRole(repo, id, "reviewer", "the last review is done"); err != nil {
		t.Fatalf("ReportWithRole: %v", err)
	}
	if _, err := os.Stat(worktree); !os.IsNotExist(err) {
		t.Fatalf("the review worktree still exists after the last report: %v", err)
	}
	if !gitFails(t, repo, "rev-parse", "--verify", "refs/heads/"+branch) {
		t.Fatalf("the review branch still exists after the last report")
	}
}

// TestCloseRemovesReviewWorktree: close ends every hand run and removes the
// review worktree once none is running.
func TestCloseRemovesReviewWorktree(t *testing.T) {
	_, _, repo := readyRepo(t)
	l := openLedger(t, repo)
	id := handTaskIn(t, l, "done")
	worktree, branch, sha := reviewTreeAt(t, repo, l, id)
	reviewEvent(t, l, id, worktree, sha)
	if _, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "pane-hand", ""); err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	startSecondHandRun(t, repo, id, "code-reviewer")
	f := &cleanFake{t: t, closeEr: map[string]error{}}
	var stderr bytes.Buffer
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &stderr})
	if err := a.Close(repo, id, "done"); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(worktree); !os.IsNotExist(err) {
		t.Fatalf("the review worktree still exists after close: %v", err)
	}
	if !gitFails(t, repo, "rev-parse", "--verify", "refs/heads/"+branch) {
		t.Fatalf("the review branch still exists after close")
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
