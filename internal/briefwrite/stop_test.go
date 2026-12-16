package briefwrite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/scratch"
)

// timeoutText is the worker timeout line the stop returns.
func timeoutText(d string) string {
	return "worker timeout after " + d + " (set worker_timeout_minutes in .anjir2/project.toml, 1 to 240)"
}

// wantsStopped fails unless task T-1 is stopped, the cause and escalate events
// are as given, and its worktree, scratch folder and branch are kept.
func (w *world) wantsStopped(reason, cause string) {
	w.t.Helper()
	task, err := w.deps.Ledger.Task("T-1")
	if err != nil {
		w.t.Fatalf("Task(T-1): %v", err)
	}
	if task.Status != "stopped" {
		w.t.Errorf("task status = %q, want stopped", task.Status)
	}
	if got := w.event("T-1", "cause"); got != cause {
		w.t.Errorf("cause event = %q, want %q", got, cause)
	}
	wtDir := filepath.Join(w.deps.WorktreesDir, "T-1")
	if got, want := w.event("T-1", "escalate"), reason+"; worktree kept at "+wtDir; got != want {
		w.t.Errorf("escalate event = %q, want %q", got, want)
	}
	if _, err := os.Stat(wtDir); err != nil {
		w.t.Errorf("worktree: %v", err)
	}
	if _, err := os.Stat(scratch.Dir(w.repo, "T-1")); err != nil {
		w.t.Errorf("scratch folder: %v", err)
	}
	if branch := runGit(w.t, w.repo, "branch", "--list", "t/T-1-brief-write"); branch == "" {
		w.t.Error("branch t/T-1-brief-write is gone, want it kept")
	}
}

// wantsRun fails unless task T-1 has exactly one run with the status and
// reason.
func (w *world) wantsRun(status, reason string) {
	w.t.Helper()
	runs, err := w.deps.Ledger.Runs("T-1")
	if err != nil {
		w.t.Fatalf("Runs(T-1): %v", err)
	}
	if len(runs) != 1 {
		w.t.Fatalf("run count = %d, want 1", len(runs))
	}
	if runs[0].Status != status || runs[0].Reason.String != reason {
		w.t.Errorf("run = status %q reason %q, want %q %q", runs[0].Status, runs[0].Reason.String, status, reason)
	}
}

// wantsBoundedClose fails unless the pane closed once on a live context with
// a deadline at most 10 s away. The 10 s is spelled here, not closeBound, so a
// changed constant fails the test.
func (w *world) wantsBoundedClose() {
	w.t.Helper()
	if !reflect.DeepEqual(w.herdr.closed, []string{"p1"}) {
		w.t.Errorf("closed = %q, want [p1]", w.herdr.closed)
	}
	if w.herdr.closeCtxErr != nil {
		w.t.Errorf("close context error = %v, want nil", w.herdr.closeCtxErr)
	}
	if w.herdr.closeLeft <= 0 || w.herdr.closeLeft > 10*time.Second {
		w.t.Errorf("close deadline = %v away, want more than 0 and at most 10s", w.herdr.closeLeft)
	}
}

// TestRunTimeoutStops checks that a failed report wait stops the task and
// closes its pane on a live bounded context, unless KeepPanes, with the cause
// outside and the worktrees kept.
func TestRunTimeoutStops(t *testing.T) {
	tests := []struct {
		name     string
		timeout  bool
		inbox    bool
		cancel   bool
		keep     bool
		closeErr error
	}{
		{name: "pane closed", timeout: true},
		{name: "close fails", timeout: true, closeErr: errors.New("herdr down")},
		{name: "keep panes", timeout: true, keep: true},
		{name: "inbox unreadable", inbox: true},
		{name: "inbox unreadable, cancelled", inbox: true, cancel: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			w.deps.WorkerTimeout = 20 * time.Millisecond
			w.deps.KeepPanes = tc.keep
			w.herdr.closeErr = tc.closeErr
			w.herdr.agent = nil
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.inbox {
				w.herdr.agent = func([]string) {
					if err := os.MkdirAll(w.deps.ReportDir, 0o755); err != nil {
						t.Errorf("create report dir: %v", err)
					}
					// A file where the task's inbox folder goes makes ReadDir fail.
					if err := os.WriteFile(filepath.Join(w.deps.ReportDir, "T-1"), nil, 0o644); err != nil {
						t.Errorf("write inbox file: %v", err)
					}
					if tc.cancel {
						cancel()
					}
				}
			}
			req, in := w.newRequest("note\n")

			res, err := Run(ctx, w.deps, w.repo, testLane, testSeat, "", req, in)
			if err == nil {
				t.Fatal("Run returned no error, want a stop")
			}
			var se stopError
			if !errors.As(err, &se) {
				t.Fatalf("Run error = %v, want a stopError", err)
			}
			reason := se.reason
			if tc.timeout {
				if want := timeoutText("20ms"); reason != want {
					t.Errorf("reason = %q, want %q", reason, want)
				}
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Error("error does not wrap context.DeadlineExceeded")
				}
			} else {
				if !strings.HasPrefix(reason, "read reports: ") {
					t.Errorf("reason = %q, want it to start with %q", reason, "read reports: ")
				}
				if errors.Is(err, context.DeadlineExceeded) {
					t.Error("error wraps context.DeadlineExceeded, want none")
				}
			}
			wantErr := "task T-1 stopped: " + reason
			if tc.closeErr != nil {
				wantErr += "\nclose pane: " + tc.closeErr.Error()
			}
			if got := err.Error(); got != wantErr {
				t.Errorf("error = %q, want %q", got, wantErr)
			}
			if res != (Result{ID: "T-1"}) {
				t.Errorf("Result = %+v, want only ID T-1", res)
			}
			w.wantsStopped(reason, "outside")
			w.wantsRun("stopped", reason)
			w.wantsAbsent(req.Out)
			w.wantsAbsent(req.Out + lockSuffix)
			if tc.keep {
				if len(w.herdr.closed) != 0 {
					t.Errorf("closed = %q, want none", w.herdr.closed)
				}
			} else {
				w.wantsBoundedClose()
			}
		})
	}
}

// TestRunCancelStops checks that a cancel during the report wait stops the
// task with reason "cancelled" and cause unset, and closes the pane on a live
// context although the caller's is cancelled.
func TestRunCancelStops(t *testing.T) {
	w := newWorld(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w.herdr.agent = func([]string) { cancel() }
	req, in := w.newRequest("note\n")

	res, err := Run(ctx, w.deps, w.repo, testLane, testSeat, "", req, in)
	wantsErr(t, err, "task T-1 stopped: cancelled")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Run error = %v, want context.Canceled", err)
	}
	if res != (Result{ID: "T-1"}) {
		t.Errorf("Result = %+v, want only ID T-1", res)
	}
	w.wantsStopped("cancelled", "unset")
	w.wantsRun("stopped", "cancelled")
	w.wantsAbsent(req.Out)
	w.wantsAbsent(req.Out + lockSuffix)
	w.wantsBoundedClose()
}
