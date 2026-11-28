package gitx

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// syncCount is baseSync under a long deadline: BaseSync's 2 s budget is for the
// board, and a loaded test machine can need longer to count.
func syncCount(t *testing.T, repo, remote, base string) (int, int, bool, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return baseSync(ctx, repo, remote, base)
}

// syncRepo is repo(t) with a temp bare remote added as origin and main pushed.
func syncRepo(t *testing.T) (string, string) {
	t.Helper()
	r := repo(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	git(t, r, "init", "--bare", "-b", "main", remote)
	git(t, r, "remote", "add", "origin", remote)
	git(t, r, "push", "-u", "origin", "main")
	return r, remote
}

// TestBaseSync: the counts compare the configured local base branch with its
// configured remote-tracking ref. Invalid refs, missing refs and empty inputs
// are unknown without an error; a nonrepository, a broken ref and a canceled
// context are errors.
func TestBaseSync(t *testing.T) {
	t.Run("empty inputs without a repository", func(t *testing.T) {
		dir := t.TempDir()
		for _, tc := range []struct{ remote, base string }{{"", "main"}, {"origin", ""}, {"", ""}} {
			ahead, behind, ok, err := BaseSync(dir, tc.remote, tc.base)
			if err != nil || ok || ahead != 0 || behind != 0 {
				t.Errorf("BaseSync(%q, %q) = %d, %d, %v, %v; want 0, 0, false, nil", tc.remote, tc.base, ahead, behind, ok, err)
			}
		}
	})

	t.Run("missing tracking ref", func(t *testing.T) {
		r := repo(t)
		ahead, behind, ok, err := syncCount(t, r, "origin", "main")
		if err != nil || ok || ahead != 0 || behind != 0 {
			t.Fatalf("no tracking ref: = %d, %d, %v, %v; want 0, 0, false, nil", ahead, behind, ok, err)
		}
	})

	t.Run("pushed branch is in sync", func(t *testing.T) {
		r, _ := syncRepo(t)
		if ahead, behind, ok, err := syncCount(t, r, "origin", "main"); err != nil || !ok || ahead != 0 || behind != 0 {
			t.Fatalf("in sync: = %d, %d, %v, %v; want 0, 0, true, nil", ahead, behind, ok, err)
		}
	})

	t.Run("two local commits are ahead", func(t *testing.T) {
		r, _ := syncRepo(t)
		commitFile(t, r, "a.txt")
		commitFile(t, r, "b.txt")
		if ahead, behind, ok, err := syncCount(t, r, "origin", "main"); err != nil || !ok || ahead != 2 || behind != 0 {
			t.Fatalf("ahead: = %d, %d, %v, %v; want 2, 0, true, nil", ahead, behind, ok, err)
		}
	})

	t.Run("two pushed commits are behind", func(t *testing.T) {
		r, _ := syncRepo(t)
		commitFile(t, r, "a.txt")
		commitFile(t, r, "b.txt")
		git(t, r, "push", "origin", "main")
		git(t, r, "reset", "--hard", "HEAD~2")
		if ahead, behind, ok, err := syncCount(t, r, "origin", "main"); err != nil || !ok || ahead != 0 || behind != 2 {
			t.Fatalf("behind: = %d, %d, %v, %v; want 0, 2, true, nil", ahead, behind, ok, err)
		}
	})

	t.Run("diverged counts both sides", func(t *testing.T) {
		r, _ := syncRepo(t)
		commitFile(t, r, "a.txt")
		commitFile(t, r, "b.txt")
		git(t, r, "push", "origin", "main")
		git(t, r, "reset", "--hard", "HEAD~2")
		commitFile(t, r, "c.txt")
		if ahead, behind, ok, err := syncCount(t, r, "origin", "main"); err != nil || !ok || ahead != 1 || behind != 2 {
			t.Fatalf("diverged: = %d, %d, %v, %v; want 1, 2, true, nil", ahead, behind, ok, err)
		}
	})

	t.Run("detached HEAD still compares the base", func(t *testing.T) {
		r, _ := syncRepo(t)
		commitFile(t, r, "a.txt")
		git(t, r, "checkout", "--detach")
		if ahead, behind, ok, err := syncCount(t, r, "origin", "main"); err != nil || !ok || ahead != 1 || behind != 0 {
			t.Fatalf("detached: = %d, %d, %v, %v; want 1, 0, true, nil", ahead, behind, ok, err)
		}
	})

	t.Run("missing local branch", func(t *testing.T) {
		r, _ := syncRepo(t)
		if ahead, behind, ok, err := syncCount(t, r, "origin", "nope"); err != nil || ok || ahead != 0 || behind != 0 {
			t.Fatalf("missing branch: = %d, %d, %v, %v; want 0, 0, false, nil", ahead, behind, ok, err)
		}
	})

	t.Run("nonrepository is an error", func(t *testing.T) {
		if _, _, ok, err := BaseSync(t.TempDir(), "origin", "main"); err == nil || ok {
			t.Fatalf("outside a repository: ok %v, err %v; want an error", ok, err)
		}
	})

	t.Run("malformed refs are refuted", func(t *testing.T) {
		r, _ := syncRepo(t)
		for _, tc := range []struct{ remote, base string }{
			{"origin", "main~1"},
			{"origin", "main..other"},
			{"up~1", "main"},
			{"origin", "-main"},
		} {
			ahead, behind, ok, err := syncCount(t, r, tc.remote, tc.base)
			if err != nil || ok || ahead != 0 || behind != 0 {
				t.Errorf("BaseSync(%q, %q) = %d, %d, %v, %v; want 0, 0, false, nil", tc.remote, tc.base, ahead, behind, ok, err)
			}
		}
	})

	t.Run("canceled context fails closed", func(t *testing.T) {
		r, _ := syncRepo(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		ahead, behind, ok, err := baseSync(ctx, r, "origin", "main")
		if err == nil || ok || ahead != 0 || behind != 0 {
			t.Fatalf("canceled: = %d, %d, %v, %v; want an error and unknown", ahead, behind, ok, err)
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("canceled: error %v does not wrap context.Canceled", err)
		}
	})
}
