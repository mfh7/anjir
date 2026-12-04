package app_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// endedHandRun leaves one hand run of task on pane, ended with status.
func endedHandRun(t *testing.T, l *ledger.Ledger, task, pane, status string) {
	t.Helper()
	if _, err := l.StartHandRun(task, "code-reviewer", "pi", "m1", pane, ""); err != nil {
		t.Fatalf("StartHandRun %s: %v", pane, err)
	}
	if _, err := l.EndHandRuns(task, "", status); err != nil {
		t.Fatalf("EndHandRuns %s: %v", pane, err)
	}
}

func countString(values []string, want string) int {
	n := 0
	for _, v := range values {
		if v == want {
			n++
		}
	}
	return n
}

// TestCloseClosesEndedHandPanes (GitHub #11): close and close with a cause
// close the pane of every ended hand run of the task, and of a running one
// as before, each pane once; a pane herdr no longer knows is no warning; a
// close that is refused closes no pane.
func TestCloseClosesEndedHandPanes(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Dir(t.TempDir()))
	t.Run("close", func(t *testing.T) {
		repo := initRepo(t)
		l := openLedger(t, repo)
		id := handTaskIn(t, l, "stopped")
		endedHandRun(t, l, id, "pane-reported", "done")
		endedHandRun(t, l, id, "pane-stopped", "stopped")
		if _, err := l.StartHandRun(id, "code-writer", "pi", "m1", "pane-running", ""); err != nil {
			t.Fatalf("StartHandRun: %v", err)
		}
		f := &cleanFake{t: t, closeEr: map[string]error{}}
		var stderr bytes.Buffer
		a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &stderr})
		if err := a.Close(repo, id, "no longer needed"); err != nil {
			t.Fatalf("Close: %v", err)
		}
		for _, pane := range []string{"pane-reported", "pane-stopped", "pane-running"} {
			if n := countString(f.closes, pane); n != 1 {
				t.Errorf("pane %s closed %d times, want once (closes = %v)", pane, n, f.closes)
			}
		}
		if stderr.Len() != 0 {
			t.Errorf("stderr = %q, want nothing", stderr.String())
		}
	})

	t.Run("cause", func(t *testing.T) {
		repo := initRepo(t)
		l := openLedger(t, repo)
		id := handTaskIn(t, l, "stopped")
		endedHandRun(t, l, id, "pane-reported", "done")
		f := &cleanFake{t: t, closeEr: map[string]error{}}
		a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &bytes.Buffer{}})
		if err := a.CloseWithCause(repo, id, "scope", "out of scope"); err != nil {
			t.Fatalf("CloseWithCause: %v", err)
		}
		if !containsString(f.closes, "pane-reported") {
			t.Fatalf("closes = %v, want pane-reported", f.closes)
		}
	})

	t.Run("gone pane is no warning", func(t *testing.T) {
		repo := initRepo(t)
		l := openLedger(t, repo)
		id := handTaskIn(t, l, "stopped")
		endedHandRun(t, l, id, "pane-gone", "done")
		f := &cleanFake{t: t, closeEr: map[string]error{"pane-gone": errors.New("herdr: pane_not_found")}}
		var stderr bytes.Buffer
		a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &stderr})
		if err := a.Close(repo, id, "reason"); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if !containsString(f.closes, "pane-gone") {
			t.Fatalf("closes = %v, want a close of pane-gone attempted", f.closes)
		}
		if stderr.Len() != 0 {
			t.Fatalf("stderr = %q, want no warning for a pane herdr no longer knows", stderr.String())
		}
	})

	t.Run("missing herdr is a warning", func(t *testing.T) {
		repo := initRepo(t)
		l := openLedger(t, repo)
		id := handTaskIn(t, l, "stopped")
		endedHandRun(t, l, id, "pane-x", "done")
		// The error the CLI runner returns when the herdr binary is missing
		// (internal/herdr/runner.go:56): it says "not found" but carries no
		// pane_not_found code.
		missing := fmt.Errorf("herdr pane close pane-x: %w", exec.ErrNotFound)
		f := &cleanFake{t: t, closeEr: map[string]error{"pane-x": missing}}
		var stderr bytes.Buffer
		a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &stderr})
		if err := a.Close(repo, id, "reason"); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if want := "anjir2: warning: close pane pane-x (hand run of " + id + "): pane close: herdr pane close pane-x: executable file not found"; !strings.Contains(stderr.String(), want) {
			t.Fatalf("stderr = %q, want %q", stderr.String(), want)
		}
	})

	t.Run("other herdr error is a warning", func(t *testing.T) {
		repo := initRepo(t)
		l := openLedger(t, repo)
		id := handTaskIn(t, l, "stopped")
		endedHandRun(t, l, id, "pane-bad", "done")
		f := &cleanFake{t: t, closeEr: map[string]error{"pane-bad": errors.New("workspace gone")}}
		var stderr bytes.Buffer
		a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &stderr})
		if err := a.Close(repo, id, "reason"); err != nil {
			t.Fatalf("Close returned a herdr error: %v", err)
		}
		if want := "anjir2: warning: close pane pane-bad (hand run of " + id + "): "; !strings.Contains(stderr.String(), want) {
			t.Fatalf("stderr = %q, want %q", stderr.String(), want)
		}
	})

	t.Run("refused close closes nothing", func(t *testing.T) {
		repo := initRepo(t)
		l := openLedger(t, repo)
		id := handTaskIn(t, l, "done")
		endedHandRun(t, l, id, "pane-reported", "done")
		f := &cleanFake{t: t, closeEr: map[string]error{}}
		a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &bytes.Buffer{}})
		if err := a.Close(repo, id, "reason"); err == nil {
			t.Fatal("Close of a done task with no running hand run succeeded; want the refusal as before")
		}
		if len(f.closes) != 0 {
			t.Fatalf("closes = %v, want none on a refused close", f.closes)
		}
	})
}

// blockingHerdr is a herdr runner whose pane close waits until its context
// ends, as a herdr that does not answer would.
type blockingHerdr struct {
	mu     sync.Mutex
	closes []string
}

func (b *blockingHerdr) Run(ctx context.Context, args ...string) (string, error) {
	if len(args) >= 3 && args[0] == "pane" && args[1] == "close" {
		b.mu.Lock()
		b.closes = append(b.closes, args[2])
		b.mu.Unlock()
		<-ctx.Done()
		return "", ctx.Err()
	}
	return "", errors.New("not answered by this fake")
}

// TestHandPaneCloseIsBounded: a herdr that does not answer holds each hand
// pane close only for the bound, the running pane's close in endHandRuns and
// the ended pane's alike; each timeout is one warning and the close succeeds.
func TestHandPaneCloseIsBounded(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Dir(t.TempDir()))
	defer app.SetHandPaneCloseTimeout(50 * time.Millisecond)()
	repo := initRepo(t)
	l := openLedger(t, repo)
	id := handTaskIn(t, l, "stopped")
	endedHandRun(t, l, id, "pane-old", "done")
	if _, err := l.StartHandRun(id, "code-writer", "pi", "m1", "pane-run", ""); err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	f := &blockingHerdr{}
	var stderr bytes.Buffer
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &stderr})
	start := time.Now()
	if err := a.Close(repo, id, "reason"); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("Close took %v with a herdr that does not answer; want the bound", took)
	}
	for _, pane := range []string{"pane-run", "pane-old"} {
		if !containsString(f.closes, pane) {
			t.Errorf("closes = %v, want %s attempted", f.closes, pane)
		}
		want := "anjir2: warning: close pane " + pane + " (hand run of " + id + "): "
		if !strings.Contains(stderr.String(), want) || !strings.Contains(stderr.String(), "deadline exceeded") {
			t.Errorf("stderr = %q, want a timeout warning for %s", stderr.String(), pane)
		}
	}
	if task, _ := l.Task(id); task.Status != "closed" {
		t.Fatalf("task status = %q, want closed", task.Status)
	}
}

// TestCloseLandedClosesEndedHandPanes (GitHub #11): a hand landing closes the
// pane of every ended hand run of the task.
func TestCloseLandedClosesEndedHandPanes(t *testing.T) {
	repo, full := handLandedRepo(t)
	l := openLedger(t, repo)
	id := landedTask(t, l, "stopped", "stopped")
	endedHandRun(t, l, id, "pane-writer", "done")
	f := &cleanFake{t: t, closeEr: map[string]error{}}
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &bytes.Buffer{}})
	if _, err := a.CloseLanded(repo, id, full[:12], "landed by hand"); err != nil {
		t.Fatalf("CloseLanded: %v", err)
	}
	if countString(f.closes, "pane-writer") != 1 {
		t.Fatalf("closes = %v, want pane-writer once", f.closes)
	}
}

// TestContinueLandingClosesHandPanes (GitHub #11): a continue that lands the
// task closes the pane of its ended hand run; a dry run closes nothing.
func TestContinueLandingClosesHandPanes(t *testing.T) {
	repo, id, _, l, _ := continueSetup(t)
	endedHandRun(t, l, id, "pane-hand", "stopped")
	fake := &resumeHerdr{fakeHerdr: &fakeHerdr{t: t, repo: repo}, alive: true}
	a := app.New(app.Opts{Herdr: fake, HerdrBin: noRealHerdr})

	if err := a.Continue(context.Background(), repo, id, true, flow.Lane{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("Continue dry run: %v", err)
	}
	if hasCall(fake.calls, "pane close pane-hand") {
		t.Fatalf("a dry run closed the hand pane: %v", fake.calls)
	}
	if err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if task, err := l.Task(id); err != nil || task.Status != "done" {
		t.Fatalf("task = %+v, %v; want done", task, err)
	}
	if !hasCall(fake.calls, "pane close pane-hand") {
		t.Fatalf("calls = %v, want pane close pane-hand", fake.calls)
	}
}

// TestResumeLandingClosesHandPanes (GitHub #11): a resume that lands the task
// closes the pane of its ended hand run.
func TestResumeLandingClosesHandPanes(t *testing.T) {
	repo, id, _, fake, a := resumeSetup(t)
	db, err := sql.Open("sqlite", filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// A hand run that ended before this flow run started; the ledger's own
	// writes refuse a hand run on a working task, so the row is written here.
	if _, err := db.Exec(`INSERT INTO runs (task, role, harness, model, pane, status, started_at, ended_at, origin) VALUES (?, 'code-reviewer', 'pi', 'm1', 'pane-hand', 'done', ?, ?, 'hand')`,
		id, time.Now().UTC().Format(time.RFC3339Nano), time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	l := openLedger(t, repo)
	reported := reportAfterDispatch(t, l, repo, id, "did the thing")
	if _, err := a.Resume(context.Background(), repo, id); err != nil {
		<-reported
		t.Fatalf("Resume: %v", err)
	}
	<-reported
	if task, err := l.Task(id); err != nil || task.Status != "done" {
		t.Fatalf("task = %+v, %v; want done", task, err)
	}
	if !hasCall(fake.calls, "pane close pane-hand") {
		t.Fatalf("calls = %v, want pane close pane-hand", fake.calls)
	}
}

func hasCall(calls []string, want string) bool {
	for _, c := range calls {
		if c == want {
			return true
		}
	}
	return false
}
