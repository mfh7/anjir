package gitx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func shortWorktreeBusyWaits(t *testing.T, waits ...time.Duration) {
	t.Helper()
	old := worktreeBusyWaits
	worktreeBusyWaits = waits
	t.Cleanup(func() { worktreeBusyWaits = old })
}

func setWorktreeBusyHook(t *testing.T, fn func()) {
	t.Helper()
	old := worktreeBusyHook
	worktreeBusyHook = fn
	t.Cleanup(func() { worktreeBusyHook = old })
}

// makeHalfWorktreeEntry writes a half-made .git/worktrees/half entry: its
// commondir is empty, as it is while another git process builds the entry.
func makeHalfWorktreeEntry(t *testing.T, r string) string {
	t.Helper()
	dir := filepath.Join(r, ".git", "worktrees", "half")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	head := git(t, r, "rev-parse", "HEAD")
	files := []struct {
		name string
		body string
	}{
		{"locked", "locked\n"},
		{"gitdir", dir + "\n"},
		{"HEAD", head + "\n"},
		{"commondir", ""},
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.name), []byte(f.body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func completeHalfWorktreeEntry(t *testing.T, half string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(half, "commondir"), []byte("../.."), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestAddWorktreeWaitsForHalfEntry: after the half entry is completed,
// AddWorktree and AddLandWorktree succeed, and the worktree is on the wanted
// branch at the base commit.
func TestAddWorktreeWaitsForHalfEntry(t *testing.T) {
	t.Run("AddWorktree", func(t *testing.T) {
		shortWorktreeBusyWaits(t, time.Millisecond)
		r := repo(t)
		base := git(t, r, "rev-parse", "main")
		half := makeHalfWorktreeEntry(t, r)
		setWorktreeBusyHook(t, func() { completeHalfWorktreeEntry(t, half) })

		dir := filepath.Join(t.TempDir(), "wt")
		if err := AddWorktree(r, dir, "ticket", "main"); err != nil {
			t.Fatalf("AddWorktree: %v", err)
		}
		if got, err := CurrentBranch(dir); err != nil || got != "ticket" {
			t.Fatalf("CurrentBranch = %q, %v, want ticket", got, err)
		}
		if got := git(t, dir, "rev-parse", "HEAD"); got != base {
			t.Fatalf("worktree HEAD = %s, want %s", got, base)
		}
	})

	t.Run("AddLandWorktree", func(t *testing.T) {
		shortWorktreeBusyWaits(t, time.Millisecond)
		r := repo(t)
		base := git(t, r, "rev-parse", "main")
		half := makeHalfWorktreeEntry(t, r)
		setWorktreeBusyHook(t, func() { completeHalfWorktreeEntry(t, half) })

		dir := filepath.Join(t.TempDir(), "land")
		branch := "anjir2-land/T-1"
		if err := AddLandWorktree(r, dir, branch, "main"); err != nil {
			t.Fatalf("AddLandWorktree: %v", err)
		}
		if got, err := CurrentBranch(dir); err != nil || got != branch {
			t.Fatalf("CurrentBranch = %q, %v, want %s", got, err, branch)
		}
		if got := git(t, dir, "rev-parse", "HEAD"); got != base {
			t.Fatalf("worktree HEAD = %s, want %s", got, base)
		}
	})
}

// TestAddWorktreeKeepsExistingBranch: a branch that is there before the first
// try, or that another process moves after the first failure, is left as it
// is and AddWorktree fails.
func TestAddWorktreeKeepsExistingBranch(t *testing.T) {
	t.Run("branch exists first", func(t *testing.T) {
		shortWorktreeBusyWaits(t, time.Millisecond)
		r := repo(t)
		git(t, r, "checkout", "-b", "ticket")
		other := commitOn(t, r, "other.txt", "other")
		git(t, r, "checkout", "main")
		makeHalfWorktreeEntry(t, r)

		dir := filepath.Join(t.TempDir(), "wt")
		if err := AddWorktree(r, dir, "ticket", "main"); err == nil {
			t.Fatal("AddWorktree with the branch already there: want error, got nil")
		}
		if got := git(t, r, "rev-parse", "ticket"); got != other {
			t.Fatalf("ticket = %s, want the existing commit %s", got, other)
		}
	})

	t.Run("branch moves after first failure", func(t *testing.T) {
		shortWorktreeBusyWaits(t, time.Millisecond)
		r := repo(t)
		git(t, r, "checkout", "-b", "other")
		other := commitOn(t, r, "other.txt", "other")
		git(t, r, "checkout", "main")
		half := makeHalfWorktreeEntry(t, r)
		setWorktreeBusyHook(t, func() {
			git(t, r, "update-ref", "refs/heads/ticket", other)
			completeHalfWorktreeEntry(t, half)
		})

		dir := filepath.Join(t.TempDir(), "wt")
		err := AddWorktree(r, dir, "ticket", "main")
		if err == nil || !strings.Contains(err.Error(), "commondir") {
			t.Fatalf("AddWorktree = %v, want the failed try's commondir error", err)
		}
		if got := git(t, r, "rev-parse", "ticket"); got != other {
			t.Fatalf("ticket = %s, want the other commit %s kept", got, other)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("worktree directory exists after the refusal: %v", err)
		}
	})
}

// TestRemoveWorktreeWaitsForHalfEntry: RemoveLandWorktree removes the folder
// and the branch and worktreeCheckoutOf answers once the half entry is
// completed.
func TestRemoveWorktreeWaitsForHalfEntry(t *testing.T) {
	t.Run("RemoveLandWorktree", func(t *testing.T) {
		shortWorktreeBusyWaits(t, time.Millisecond)
		r := repo(t)
		wt := filepath.Join(t.TempDir(), "wt")
		if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
			t.Fatal(err)
		}
		half := makeHalfWorktreeEntry(t, r)
		setWorktreeBusyHook(t, func() { completeHalfWorktreeEntry(t, half) })

		if err := RemoveLandWorktree(r, wt, "ticket"); err != nil {
			t.Fatalf("RemoveLandWorktree: %v", err)
		}
		if _, err := os.Stat(wt); !os.IsNotExist(err) {
			t.Fatalf("worktree directory is still there: %v", err)
		}
		if _, err := run(r, "rev-parse", "--verify", "refs/heads/ticket"); err == nil {
			t.Fatal("branch ticket is still there")
		}
	})

	t.Run("branch delete retries", func(t *testing.T) {
		shortWorktreeBusyWaits(t, time.Millisecond)
		r := repo(t)
		git(t, r, "branch", "ticket", "main")
		half := makeHalfWorktreeEntry(t, r)
		setWorktreeBusyHook(t, func() { completeHalfWorktreeEntry(t, half) })

		dir := filepath.Join(t.TempDir(), "already-gone")
		if err := RemoveLandWorktree(r, dir, "ticket"); err != nil {
			t.Fatalf("RemoveLandWorktree: %v", err)
		}
		if _, err := run(r, "rev-parse", "--verify", "refs/heads/ticket"); err == nil {
			t.Fatal("branch ticket is still there")
		}
	})

	t.Run("worktreeCheckoutOf", func(t *testing.T) {
		shortWorktreeBusyWaits(t, time.Millisecond)
		r := repo(t)
		wt := filepath.Join(t.TempDir(), "wt")
		if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
			t.Fatal(err)
		}
		half := makeHalfWorktreeEntry(t, r)
		setWorktreeBusyHook(t, func() { completeHalfWorktreeEntry(t, half) })

		dir, ok, err := worktreeCheckoutOf(r, "ticket")
		if err != nil || !ok {
			t.Fatalf("worktreeCheckoutOf = %q, %v, %v, want the ticket worktree", dir, ok, err)
		}
		want, err := filepath.EvalSymlinks(wt)
		if err != nil {
			t.Fatal(err)
		}
		got, err := filepath.EvalSymlinks(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("worktreeCheckoutOf dir = %q, want %q", dir, want)
		}
	})
}

// TestHalfEntryThatStays: an entry that is never completed returns git's
// commondir error after the last wait, and another error is not repeated.
func TestHalfEntryThatStays(t *testing.T) {
	t.Run("last wait returns git error", func(t *testing.T) {
		waits := []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
		shortWorktreeBusyWaits(t, waits...)
		r := repo(t)
		makeHalfWorktreeEntry(t, r)
		hooks := 0
		setWorktreeBusyHook(t, func() { hooks++ })

		_, _, err := worktreeCheckoutOf(r, "main")
		if err == nil || !strings.Contains(err.Error(), "commondir") {
			t.Fatalf("worktreeCheckoutOf = %v, want git's commondir error", err)
		}
		if hooks != len(waits) {
			t.Fatalf("hooks after waits = %d, want %d", hooks, len(waits))
		}
	})

	t.Run("other error is not repeated", func(t *testing.T) {
		calls := 0
		boom := errors.New("boom")
		_, err := worktreeBusy(t.TempDir(), func(string, ...string) (string, error) {
			calls++
			return "", boom
		}, nil, "worktree", "list")
		if !errors.Is(err, boom) || calls != 1 {
			t.Fatalf("worktreeBusy = %v after %d calls, want boom after one", err, calls)
		}
	})
}
