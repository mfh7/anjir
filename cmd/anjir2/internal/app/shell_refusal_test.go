package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// errNoShellForTest is the shell check the refusal tests replace the real one
// with.
var errNoShellForTest = errors.New("no sh found: test refusal")

// TestRunRefusesWithoutShell: a failing shell check refuses the run with its
// error before anything is recorded: no ledger is created.
func TestRunRefusesWithoutShell(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "")
	wt := filepath.Join(t.TempDir(), "worktrees")
	repo := diskProject(t, 0, wt)
	a := New(Opts{ShellCheck: func() error { return errNoShellForTest }})
	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if !errors.Is(err, errNoShellForTest) {
		t.Fatalf("Run error = %v, want %v", err, errNoShellForTest)
	}
	if _, err := os.Stat(filepath.Join(repo, ledgerPath)); !os.IsNotExist(err) {
		t.Fatalf("a run refused without a shell created the ledger (stat: %v)", err)
	}
}

// taskSnapshot is a copy of the task row, its runs and its events, which a
// refusal must leave alone.
type taskSnapshot struct {
	task   ledger.Task
	runs   []ledger.Run
	events []ledger.Event
}

// snapshotTask reads the task row, its runs and its events.
func snapshotTask(t *testing.T, repo, id string) taskSnapshot {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ledgerPath))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	defer l.Close()
	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	runs, err := l.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	return taskSnapshot{task: task, runs: runs, events: events}
}

// TestContinueAndResumeRefuseWithoutShell: a failing shell check refuses a
// real continue and a resume with its error, so a missing sh costs no fix
// round: the task row, its runs and its events stay as they were.
func TestContinueAndResumeRefuseWithoutShell(t *testing.T) {
	wt := filepath.Join(t.TempDir(), "worktrees")
	repo := diskProject(t, 0, wt)
	l, err := ledger.Open(filepath.Join(repo, ledgerPath))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	id, err := l.NewTask("Stopped task", "one-shot", "t/1-stopped")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	runID, err := l.StartRun(id, "writer", "pi", "test/model", "pane-1", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := l.EndRun(runID, "ok", ""); err != nil {
		t.Fatalf("EndRun: %v", err)
	}
	if err := l.AddEvent(id, "cause", "outside"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatalf("close ledger: %v", err)
	}
	before := snapshotTask(t, repo, id)

	a := New(Opts{ShellCheck: func() error { return errNoShellForTest }})
	if err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, io.Discard); !errors.Is(err, errNoShellForTest) {
		t.Errorf("Continue error = %v, want %v", err, errNoShellForTest)
	}
	if _, err := a.Resume(context.Background(), repo, id); !errors.Is(err, errNoShellForTest) {
		t.Errorf("Resume error = %v, want %v", err, errNoShellForTest)
	}
	if after := snapshotTask(t, repo, id); !reflect.DeepEqual(after, before) {
		t.Errorf("the refusals changed the task:\nbefore %+v\nafter  %+v", before, after)
	}
}

// TestGoalEvidenceCancelStopsOwnGroupChild: a cancel ends a background child
// that job control put in its own process group, with the tree kill a timeout
// uses. The shell command runs without the context, so os/exec does not kill
// the shell first and race runTreeCtx's kill, which would orphan the child.
func TestGoalEvidenceCancelStopsOwnGroupChild(t *testing.T) {
	for range 8 {
		repo := t.TempDir()
		pidFile := filepath.Join(repo, "pid")
		command := fmt.Sprintf("set -m; sleep 40 & echo $! > '%s'; wait", pidFile)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		type result struct {
			stdout, failure string
			err             error
		}
		done := make(chan result, 1)
		go func() {
			stdout, failure, err := runGoalEvidence(ctx, repo, command, 30*time.Second)
			done <- result{stdout, failure, err}
		}()
		pid := waitPID(t, pidFile)
		t.Cleanup(func() {
			if p, err := os.FindProcess(pid); err == nil {
				_ = p.Kill()
			}
		})
		time.Sleep(100 * time.Millisecond)
		cancel()
		res := <-done
		if res.stdout != "" || res.failure != "" {
			t.Errorf("stdout, failure = %q, %q; want both empty", res.stdout, res.failure)
		}
		if !errors.Is(res.err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", res.err)
		}
		waitGone(t, New(Opts{}), pid, 5*time.Second)
	}
}
