package briefwrite

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/briefwrite/internal/lock"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

func TestRunCreatesTaskRow(t *testing.T) {
	tests := []struct {
		name  string
		build func(*world) (Request, Inputs)
		title string
	}{
		{
			name:  "new mode",
			build: func(w *world) (Request, Inputs) { return w.newRequest("note\n") },
			title: "brief write: note.md",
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
			if res.ID != "T-1" {
				t.Fatalf("Result = %+v, want ID T-1", res)
			}
			w.wantsTask("T-1", tc.title, "closed")
			if got := w.taskCount(); got != 1 {
				t.Fatalf("task count = %d, want 1", got)
			}
			w.wantsAbsent(req.Out + lockSuffix)
			if pid, ok, err := w.deps.Ledger.ClientPID("T-1"); err != nil || !ok || pid != os.Getpid() {
				t.Fatalf("client pid = %d, %v (%v); want this process %d", pid, ok, err, os.Getpid())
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

// TestRunRefusesOutInsideCleanupTree checks that Run refuses an output under
// the worktrees folder or the scratch root, also through a symlinked name, a
// symlink followed by "..", or a case alias, under the lock and before the task
// row, and accepts a sibling folder whose name only starts like a root and the
// folder that holds a root.
func TestRunRefusesOutInsideCleanupTree(t *testing.T) {
	tests := []struct {
		name string
		// folder returns the output's folder, which the test creates, and the
		// root the refusal names ("" for none).
		folder func(*world) (string, string)
		held   bool // the test holds the output's lock
	}{
		{name: "worktrees folder", folder: func(w *world) (string, string) {
			return filepath.Join(w.deps.WorktreesDir, "sub"), w.deps.WorktreesDir
		}},
		{name: "scratch root", folder: func(w *world) (string, string) {
			return scratch.Root(w.repo), scratch.Root(w.repo)
		}},
		{name: "symlinked worktrees folder", folder: func(w *world) (string, string) {
			if err := os.MkdirAll(w.deps.WorktreesDir, 0o755); err != nil {
				w.t.Fatal(err)
			}
			symlink(w.t, w.dir, "link", w.deps.WorktreesDir)
			return filepath.Join(w.dir, "link"), w.deps.WorktreesDir
		}},
		// The kernel resolves link before "..", so out lands in WorktreesDir.
		{name: "dot-dot through a link", folder: func(w *world) (string, string) {
			if err := os.MkdirAll(filepath.Join(w.deps.WorktreesDir, "sub"), 0o755); err != nil {
				w.t.Fatal(err)
			}
			symlink(w.t, w.dir, "link", filepath.Join(w.deps.WorktreesDir, "sub"))
			return filepath.Join(w.dir, "link") + string(filepath.Separator) + "..", w.deps.WorktreesDir
		}},
		{name: "case alias", folder: func(w *world) (string, string) {
			if err := os.MkdirAll(w.deps.WorktreesDir, 0o755); err != nil {
				w.t.Fatal(err)
			}
			alias := filepath.Join(w.dir, strings.ToUpper(filepath.Base(w.deps.WorktreesDir)))
			if _, err := os.Stat(alias); err != nil {
				w.t.Skipf("case-sensitive disk: %v", err)
			}
			return alias, w.deps.WorktreesDir
		}},
		{name: "sibling with the same prefix", folder: func(w *world) (string, string) {
			if err := os.MkdirAll(w.deps.WorktreesDir, 0o755); err != nil {
				w.t.Fatal(err)
			}
			return w.deps.WorktreesDir + "-other", ""
		}},
		{name: "parent of a root", folder: func(w *world) (string, string) {
			if err := os.MkdirAll(w.deps.WorktreesDir, 0o755); err != nil {
				w.t.Fatal(err)
			}
			return w.dir, ""
		}},
		// A check before lock.Take would refuse with the inside text instead.
		{name: "lock held", held: true, folder: func(w *world) (string, string) {
			return filepath.Join(w.deps.WorktreesDir, "sub"), w.deps.WorktreesDir
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			folder, root := tc.folder(w)
			if err := os.MkdirAll(folder, 0o755); err != nil {
				t.Fatal(err)
			}
			req, in := w.newRequest("note\n")
			req.Out = folder + string(filepath.Separator) + "out.md" // not Join: it cleans ".."
			want := "brief write: the output " + req.Out + " is inside " + root + ", which brief write cleans up"
			if tc.held {
				held, err := lock.Take(req.Out)
				if err != nil {
					t.Fatalf("Take: %v", err)
				}
				t.Cleanup(func() { _ = held.Release() })
				want = fmt.Sprintf("brief write: another call is writing %s (lock %s held by pid %d)",
					req.Out, req.Out+lockSuffix, os.Getpid())
			}

			res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
			if root == "" {
				if err != nil {
					t.Fatalf("Run: %v", err)
				}
				w.wantsTask("T-1", "brief write: note.md", "closed")
				return
			}
			wantsErr(t, err, want)
			if res != (Result{}) {
				t.Errorf("Result = %+v, want the zero Result", res)
			}
			if got := w.taskCount(); got != 0 {
				t.Errorf("task count = %d, want 0", got)
			}
			if w.herdr.cwd != "" {
				t.Errorf("a pane started in %s, want none", w.herdr.cwd)
			}
			if !tc.held {
				w.wantsAbsent(req.Out + lockSuffix)
			}
		})
	}
}
