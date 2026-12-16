package briefwrite

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/briefwrite/internal/lock"
)

// lockSuffix is the suffix the lock appends to an output path. The lock package
// keeps it unexported, so a test spells it here.
const lockSuffix = ".brief-write.lock"

// wantsTask fails unless task id has the given title, tier one-shot, status
// working and no branch.
func (w *world) wantsTask(id, title string) {
	w.t.Helper()
	task, err := w.deps.Ledger.Task(id)
	if err != nil {
		w.t.Fatalf("Task(%s): %v", id, err)
	}
	if task.Title != title || task.Tier != "one-shot" || task.Status != "working" || task.Branch != "" {
		w.t.Fatalf("task %s = %+v, want title %q, tier one-shot, status working, no branch", id, task, title)
	}
}

func TestRunCreatesTaskRow(t *testing.T) {
	tests := []struct {
		name      string
		build     func(*world) (Request, Inputs)
		title     string
		outAbsent bool
	}{
		{
			name:      "new mode",
			build:     func(w *world) (Request, Inputs) { return w.newRequest("note\n") },
			title:     "brief write: note.md",
			outAbsent: true,
		},
		{
			name:  "fix mode",
			build: func(w *world) (Request, Inputs) { return w.fixRequest("old brief\n", "fix it\n") },
			title: "brief write: brief.md",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			req, in := tc.build(w)

			res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if res != (Result{ID: "T-1"}) {
				t.Fatalf("Result = %+v, want only ID T-1", res)
			}
			w.wantsTask("T-1", tc.title)
			if got := w.taskCount(); got != 1 {
				t.Fatalf("task count = %d, want 1", got)
			}
			w.wantsAbsent(req.Out + lockSuffix)
			if tc.outAbsent {
				w.wantsAbsent(req.Out)
			}
		})
	}
}

func TestRunRefusesHeldLock(t *testing.T) {
	tests := []struct {
		name     string
		outFirst bool
	}{
		{name: "out absent"},
		// The output already exists and the test never called CheckOut, so a
		// CheckOut before Take would refuse with the exists text instead.
		{name: "out exists", outFirst: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			req := Request{
				Mode: ModeNew,
				From: writeInputFile(w.t, w.dir, "note.md", "note\n"),
				Out:  filepath.Join(w.dir, "out.md"),
			}
			in, err := Read(req, nil)
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			if tc.outFirst {
				writeInputFile(w.t, w.dir, "out.md", "taken\n")
			}
			held, err := lock.Take(req.Out)
			if err != nil {
				t.Fatalf("Take: %v", err)
			}
			t.Cleanup(func() { _ = held.Release() })

			res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
			busy := fmt.Sprintf("brief write: another call is writing %s (lock %s held by pid %d)",
				req.Out, req.Out+lockSuffix, os.Getpid())
			wantsErr(t, err, busy)
			if res != (Result{}) {
				t.Fatalf("Result = %+v, want the zero Result", res)
			}
			if got := w.taskCount(); got != 0 {
				t.Fatalf("task count = %d, want 0", got)
			}
		})
	}
}

func TestRunRechecksOutputUnderLock(t *testing.T) {
	w := newWorld(t)
	req := Request{
		Mode: ModeNew,
		From: writeInputFile(w.t, w.dir, "note.md", "note\n"),
		Out:  filepath.Join(w.dir, "out.md"),
	}
	in, err := Read(req, nil)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if err := CheckOut(req); err != nil {
		t.Fatalf("CheckOut: %v", err)
	}
	// The output appears after the caller's check, before Run takes the lock.
	writeInputFile(w.t, w.dir, "out.md", "raced\n")

	res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
	wantsExistsErr(t, err, req.Out)
	if res != (Result{}) {
		t.Fatalf("Result = %+v, want the zero Result", res)
	}
	if got := w.taskCount(); got != 0 {
		t.Fatalf("task count = %d, want 0", got)
	}
	w.wantsAbsent(req.Out + lockSuffix)
}

func TestRunRechecksBriefUnderLock(t *testing.T) {
	w := newWorld(t)
	req, in := w.fixRequest("old brief\n", "fix it\n")
	// The brief changes after Read, before Run takes the lock.
	writeInputFile(w.t, w.dir, "brief.md", "new brief\n")

	res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
	wantsErr(t, err, "brief write: the brief "+req.Brief+" changed after it was read; call brief write again")
	if res != (Result{}) {
		t.Fatalf("Result = %+v, want the zero Result", res)
	}
	if got := w.taskCount(); got != 0 {
		t.Fatalf("task count = %d, want 0", got)
	}
	w.wantsAbsent(req.Out + lockSuffix)
}
