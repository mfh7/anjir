package gitx

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestAddDetachedWorktreeAtRev: the new worktree is checked out at the given
// commit and on no branch.
func TestAddDetachedWorktreeAtRev(t *testing.T) {
	r := repo(t)
	if err := os.WriteFile(filepath.Join(r, "second.txt"), []byte("second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", "second.txt")
	git(t, r, "commit", "-m", "second")
	rev := git(t, r, "rev-parse", "HEAD")

	dir := filepath.Join(t.TempDir(), "land")
	if err := AddDetachedWorktree(r, dir, rev); err != nil {
		t.Fatalf("AddDetachedWorktree: %v", err)
	}
	if got := git(t, dir, "rev-parse", "HEAD"); got != rev {
		t.Fatalf("worktree HEAD = %s, want %s", got, rev)
	}
	if _, err := run(dir, "symbolic-ref", "--short", "HEAD"); err == nil {
		t.Fatal("the worktree is on a branch, want a detached HEAD")
	}
	if _, err := os.Stat(filepath.Join(dir, "second.txt")); err != nil {
		t.Fatalf("the worktree lacks the commit's file: %v", err)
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
		if err := AddDetachedWorktree(r, dir, "main"); err != nil {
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
		if err := AddDetachedWorktree(r, dir, "main"); err != nil {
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
