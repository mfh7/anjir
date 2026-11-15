package gitx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAddLandWorktreeIsOnBranch: the new worktree is checked out on the land
// branch at the given commit.
func TestAddLandWorktreeIsOnBranch(t *testing.T) {
	r := repo(t)
	if err := os.WriteFile(filepath.Join(r, "second.txt"), []byte("second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", "second.txt")
	git(t, r, "commit", "-m", "second")
	rev := git(t, r, "rev-parse", "HEAD")
	branch := "anjir2-land/T-1"

	dir := filepath.Join(t.TempDir(), "land")
	if err := AddLandWorktree(r, dir, branch, rev); err != nil {
		t.Fatalf("AddLandWorktree: %v", err)
	}
	if got, err := CurrentBranch(dir); err != nil || got != branch {
		t.Fatalf("CurrentBranch = %q, %v, want %s", got, err, branch)
	}
	if got := git(t, dir, "rev-parse", "HEAD"); got != rev {
		t.Fatalf("worktree HEAD = %s, want %s", got, rev)
	}
	if _, err := os.Stat(filepath.Join(dir, "second.txt")); err != nil {
		t.Fatalf("the worktree lacks the commit's file: %v", err)
	}
}

// TestAddLandWorktreeResetsLeftoverBranch: a land branch a crashed land left
// behind is reset to the new revision.
func TestAddLandWorktreeResetsLeftoverBranch(t *testing.T) {
	r := repo(t)
	branch := "anjir2-land/T-1"
	git(t, r, "branch", branch, "main")
	if err := os.WriteFile(filepath.Join(r, "second.txt"), []byte("second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", "second.txt")
	git(t, r, "commit", "-m", "second")
	rev := git(t, r, "rev-parse", "HEAD")

	dir := filepath.Join(t.TempDir(), "land")
	if err := AddLandWorktree(r, dir, branch, rev); err != nil {
		t.Fatalf("AddLandWorktree over a leftover branch: %v", err)
	}
	if got := git(t, dir, "rev-parse", "HEAD"); got != rev {
		t.Fatalf("worktree HEAD = %s, want %s", got, rev)
	}
	if got := git(t, r, "rev-parse", "refs/heads/"+branch); got != rev {
		t.Fatalf("branch = %s, want %s", got, rev)
	}
}

// TestRemoveLandWorktreeDeletesBranch: the worktree and its branch go, a
// missing branch is fine, and a branch whose directory is gone is deleted.
func TestRemoveLandWorktreeDeletesBranch(t *testing.T) {
	r := repo(t)
	branch := "anjir2-land/T-1"
	dir := filepath.Join(t.TempDir(), "land")
	if err := AddLandWorktree(r, dir, branch, "main"); err != nil {
		t.Fatalf("AddLandWorktree: %v", err)
	}
	if err := RemoveLandWorktree(r, dir, branch); err != nil {
		t.Fatalf("RemoveLandWorktree: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the land worktree is still there: %v", err)
	}
	if _, err := run(r, "rev-parse", "--verify", "refs/heads/"+branch); err == nil {
		t.Fatalf("branch %s is still there", branch)
	}
	if err := RemoveLandWorktree(r, dir, branch); err != nil {
		t.Fatalf("second RemoveLandWorktree: %v", err)
	}

	if err := AddLandWorktree(r, dir, branch, "main"); err != nil {
		t.Fatalf("AddLandWorktree again: %v", err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("remove the worktree directory by hand: %v", err)
	}
	if err := RemoveLandWorktree(r, dir, branch); err != nil {
		t.Fatalf("RemoveLandWorktree with the directory gone: %v", err)
	}
	if _, err := run(r, "rev-parse", "--verify", "refs/heads/"+branch); err == nil {
		t.Fatalf("branch %s survived a remove without its directory", branch)
	}
}

// TestRemoveLandWorktreeReportsLookupError: a branch lookup that fails for
// another reason than a missing ref is an error, not a silent success.
func TestRemoveLandWorktreeReportsLookupError(t *testing.T) {
	r := repo(t)
	dir := filepath.Join(t.TempDir(), "land")
	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$1\" in\nrev-parse) echo 'fatal: cannot read objects: Permission denied' >&2; exit 128;;\nesac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	err := RemoveLandWorktree(r, dir, "anjir2-land/T-1")
	if err == nil {
		t.Fatal("RemoveLandWorktree with a failing ref lookup: want an error, got nil")
	}
	if !strings.Contains(err.Error(), "Permission denied") {
		t.Fatalf("RemoveLandWorktree error = %v, want the lookup failure", err)
	}
}

// TestSquashIntoReturnsTree: the returned tree is the squash result, and a
// real conflict is ErrMergeConflict.
func TestSquashIntoReturnsTree(t *testing.T) {
	t.Run("tree", func(t *testing.T) {
		r := repo(t)
		wt := filepath.Join(t.TempDir(), "ticket")
		if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(wt, "new.txt"), []byte("new\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, wt, "add", "new.txt")
		git(t, wt, "commit", "-m", "ticket work")

		dir := filepath.Join(t.TempDir(), "land")
		if err := AddLandWorktree(r, dir, "anjir2-land/T-1", "main"); err != nil {
			t.Fatal(err)
		}
		tree, err := SquashInto(dir, "ticket")
		if err != nil {
			t.Fatalf("SquashInto: %v", err)
		}
		if want := git(t, r, "rev-parse", "ticket^{tree}"); tree != want {
			t.Fatalf("SquashInto tree = %s, want %s", tree, want)
		}
	})
	t.Run("conflict", func(t *testing.T) {
		r := repo(t)
		wt := filepath.Join(t.TempDir(), "ticket")
		if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(wt, "file.txt"), []byte("ticket\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, wt, "add", "file.txt")
		git(t, wt, "commit", "-m", "ticket change")
		if err := os.WriteFile(filepath.Join(r, "file.txt"), []byte("main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, r, "add", "file.txt")
		git(t, r, "commit", "-m", "main change")

		dir := filepath.Join(t.TempDir(), "land")
		if err := AddLandWorktree(r, dir, "anjir2-land/T-1", "main"); err != nil {
			t.Fatal(err)
		}
		if _, err := SquashInto(dir, "ticket"); !errors.Is(err, ErrMergeConflict) {
			t.Fatalf("SquashInto error = %v, want ErrMergeConflict", err)
		}
	})
}

// TestMergeBaseExported: MergeBase is the fork point of the two revisions.
func TestMergeBaseExported(t *testing.T) {
	r := repo(t)
	base := git(t, r, "rev-parse", "HEAD")
	wt := filepath.Join(t.TempDir(), "ticket")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "new.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wt, "add", "new.txt")
	git(t, wt, "commit", "-m", "ticket work")
	if err := os.WriteFile(filepath.Join(r, "main.txt"), []byte("main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", "main.txt")
	git(t, r, "commit", "-m", "main work")

	got, err := MergeBase(r, "main", "ticket")
	if err != nil {
		t.Fatalf("MergeBase: %v", err)
	}
	if got != base {
		t.Fatalf("MergeBase = %s, want the fork point %s", got, base)
	}
}

// TestTreeOfCommit: TreeOf is the commit's tree, and an unknown revision is an
// error.
func TestTreeOfCommit(t *testing.T) {
	r := repo(t)
	want := git(t, r, "rev-parse", "HEAD^{tree}")
	got, err := TreeOf(r, "HEAD")
	if err != nil {
		t.Fatalf("TreeOf: %v", err)
	}
	if got != want {
		t.Fatalf("TreeOf = %s, want %s", got, want)
	}
	if _, err := TreeOf(r, "no-such-rev"); err == nil {
		t.Fatal("TreeOf of an unknown revision: want an error")
	}
}
