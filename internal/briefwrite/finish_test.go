package briefwrite

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/scratch"
)

// wantsClosedCall fails unless the call succeeded with the full Result, the
// output holds the draft, and the task, run, events and cleanup are as a
// success leaves them.
func (w *world) wantsClosedCall(res Result, out string) {
	w.t.Helper()
	sumBytes := sha256.Sum256([]byte(testDraft))
	want := Result{ID: "T-1", Out: out, SHA: hex.EncodeToString(sumBytes[:]), Bytes: len(testDraft)}
	if res != want {
		w.t.Errorf("Result = %+v, want %+v", res, want)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		w.t.Errorf("read output %s: %v", out, err)
	} else if string(raw) != testDraft {
		w.t.Errorf("output = %q, want %q", raw, testDraft)
	}
	task, err := w.deps.Ledger.Task("T-1")
	if err != nil {
		w.t.Errorf("Task(T-1): %v", err)
	} else if task.Status != "closed" {
		w.t.Errorf("task status = %q, want closed", task.Status)
	}
	if got := w.event("T-1", "report"); got != "drafted" {
		w.t.Errorf("report event = %q, want drafted", got)
	}
	if got := w.event("T-1", "close"); got != out {
		w.t.Errorf("close event = %q, want %q", got, out)
	}
	runs, err := w.deps.Ledger.Runs("T-1")
	if err != nil {
		w.t.Errorf("Runs(T-1): %v", err)
	} else if len(runs) != 1 {
		w.t.Errorf("run count = %d, want 1", len(runs))
	} else if runs[0].Status != "done" {
		w.t.Errorf("run status = %q, want done", runs[0].Status)
	}
	w.wantsAbsent(filepath.Join(w.deps.WorktreesDir, "T-1"))
	w.wantsAbsent(scratch.Dir(w.repo, "T-1"))
	w.wantsAbsent(out + lockSuffix)
	if branch := runGit(w.t, w.repo, "branch", "--list", "t/T-1-brief-write"); branch != "" {
		w.t.Errorf("branch = %q, want none", branch)
	}
}

// TestRunNewModeSuccess runs a new-mode call through the default agent and
// checks the full success: the moved output, the ledger records, the cleanup,
// and the lock and the task status at the moment the pane closes.
func TestRunNewModeSuccess(t *testing.T) {
	w := newWorld(t)
	req, in := w.newRequest("note\n")
	closedRan := false
	lockLine, statusAtClose := "", ""
	w.herdr.onClose = func() {
		closedRan = true
		raw, err := os.ReadFile(req.Out + lockSuffix)
		if err != nil {
			t.Errorf("read lock: %v", err)
		} else {
			lockLine = string(raw)
		}
		task, err := w.deps.Ledger.Task("T-1")
		if err != nil {
			t.Errorf("Task(T-1): %v", err)
		} else {
			statusAtClose = task.Status
		}
	}

	res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	w.wantsClosedCall(res, req.Out)
	if want := fmt.Sprintf("%d T-1\n", os.Getpid()); lockLine != want {
		t.Errorf("lock line at ClosePane = %q, want %q", lockLine, want)
	}
	if statusAtClose != "closed" {
		t.Errorf("task status at ClosePane = %q, want closed", statusAtClose)
	}
	if !closedRan {
		t.Error("ClosePane callback did not run")
	}
	if !reflect.DeepEqual(w.herdr.closed, []string{"p1"}) {
		t.Errorf("closed = %q, want [p1]", w.herdr.closed)
	}
}

// TestRunFixModeSuccess runs an in-place fix-mode call with KeepPanes true: the
// brief is replaced by a draft whose sha256 differs from the input's, and the
// pane stays open.
func TestRunFixModeSuccess(t *testing.T) {
	w := newWorld(t)
	w.deps.KeepPanes = true
	req, in := w.fixRequest("old brief\n", "fix it\n")
	inputSHA, err := FileSHA256(req.Brief)
	if err != nil {
		t.Fatalf("FileSHA256: %v", err)
	}

	res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	w.wantsClosedCall(res, req.Brief)
	if res.SHA == inputSHA {
		t.Errorf("Result.SHA = %q, want different from the input brief's %q", res.SHA, inputSHA)
	}
	if len(w.herdr.closed) != 0 {
		t.Errorf("closed = %q, want none", w.herdr.closed)
	}
}

// TestRunReportRouteWorkerOnly pins the worker report route: a report under the
// seat's own role is never read, so the deadline ends the wait with the output
// untouched; a worker report present when the wait reads wins, even when the
// wait's context is already done.
func TestRunReportRouteWorkerOnly(t *testing.T) {
	t.Run("seat role", func(t *testing.T) {
		w := newWorld(t)
		w.deps.WorkerTimeout = 20 * time.Millisecond
		w.herdr.agent = w.agent([]byte(testDraft), role)
		req, in := w.newRequest("note\n")

		res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
		wantsErr(t, err, "task T-1 stopped: "+timeoutText("20ms"))
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Run error = %v, want context.DeadlineExceeded", err)
		}
		if res != (Result{ID: "T-1"}) {
			t.Fatalf("Result = %+v, want only ID T-1", res)
		}
		w.wantsAbsent(req.Out)
		if _, err := os.Stat(filepath.Join(scratch.Dir(w.repo, "T-1"), "brief.md")); err != nil {
			t.Errorf("draft: %v", err)
		}
		if got := w.event("T-1", "report"); got != "" {
			t.Errorf("report event = %q, want none", got)
		}
		matches, err := filepath.Glob(filepath.Join(w.deps.ReportDir, "T-1", "*.brief-writer.txt"))
		if err != nil {
			t.Fatalf("Glob: %v", err)
		}
		if len(matches) != 1 {
			t.Errorf("seat-role reports = %q, want one unconsumed", matches)
		}
		runs, err := w.deps.Ledger.Runs("T-1")
		if err != nil {
			t.Fatalf("Runs: %v", err)
		}
		if len(runs) != 1 {
			t.Fatalf("run count = %d, want 1", len(runs))
		}
		if runs[0].Status == "done" {
			t.Errorf("run status = %q, want not done", runs[0].Status)
		}
	})

	t.Run("worker report after the deadline", func(t *testing.T) {
		w := newWorld(t)
		req, in := w.newRequest("note\n")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		res, err := Run(ctx, w.deps, w.repo, testLane, testSeat, "", req, in)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		w.wantsClosedCall(res, req.Out)
		w.wantsBoundedClose()
	})
}

// TestRunDraftRefusalKeepsOutput checks that each failed draft stops the task
// with Draft's own text, the cause outside only for the over-cap draft, the
// output as it was, no close event, and the run still done.
func TestRunDraftRefusalKeepsOutput(t *testing.T) {
	tests := []struct {
		name      string
		setup     func(*world) (Request, Inputs)
		want      func(*world) string
		cause     string
		outAbsent bool
		outWant   string
	}{
		{
			name: "no draft",
			setup: func(w *world) (Request, Inputs) {
				w.herdr.agent = w.agent(nil, "")
				return w.newRequest("note\n")
			},
			want: func(w *world) string {
				return "brief write: the brief-writer reported but wrote no draft at " +
					filepath.Join(scratch.Dir(w.repo, "T-1"), "brief.md")
			},
			cause:     "unset",
			outAbsent: true,
		},
		{
			name: "empty draft",
			setup: func(w *world) (Request, Inputs) {
				w.herdr.agent = w.agent([]byte(" \n"), "")
				return w.newRequest("note\n")
			},
			want: func(*world) string {
				return "brief write: the draft is empty"
			},
			cause:     "unset",
			outAbsent: true,
		},
		{
			name: "over-cap draft",
			setup: func(w *world) (Request, Inputs) {
				w.herdr.agent = w.agent([]byte(strings.Repeat("a", MaxBytes+1)), "")
				return w.newRequest("note\n")
			},
			want: func(*world) string {
				return "brief write: the draft is over 128 KiB (131072 bytes)"
			},
			cause:     "outside",
			outAbsent: true,
		},
		{
			name: "unchanged fix",
			setup: func(w *world) (Request, Inputs) {
				req, in := w.fixRequest("old brief\n", "fix it\n")
				w.herdr.agent = w.agent([]byte("old brief\n"), "")
				return req, in
			},
			want: func(*world) string {
				return "brief write: the fixed brief is unchanged from its input brief (same sha256)"
			},
			cause:   "unset",
			outWant: "old brief\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			req, in := tc.setup(w)

			res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
			wantsErr(t, err, "task T-1 stopped: "+tc.want(w))
			if res != (Result{ID: "T-1"}) {
				t.Fatalf("Result = %+v, want only ID T-1", res)
			}
			if tc.outAbsent {
				w.wantsAbsent(req.Out)
			} else {
				raw, err := os.ReadFile(req.Out)
				if err != nil {
					t.Errorf("read output %s: %v", req.Out, err)
				} else if string(raw) != tc.outWant {
					t.Errorf("output = %q, want %q", raw, tc.outWant)
				}
			}
			if got := w.event("T-1", "close"); got != "" {
				t.Errorf("close event = %q, want none", got)
			}
			w.wantsStopped(tc.want(w), tc.cause)
			w.wantsRun("done", "")
		})
	}
}

// TestRunCleanupErrorKeepsResult checks that a failed ClosePane is joined to the
// call's error while the worktree, the branch and the scratch folder are still
// removed and the full Result comes back.
func TestRunCleanupErrorKeepsResult(t *testing.T) {
	w := newWorld(t)
	w.herdr.closeErr = errors.New("herdr down")
	req, in := w.newRequest("note\n")

	res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
	if !errors.Is(err, w.herdr.closeErr) {
		t.Fatalf("Run error = %v, want herdr down", err)
	}
	w.wantsClosedCall(res, req.Out)
}
