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
