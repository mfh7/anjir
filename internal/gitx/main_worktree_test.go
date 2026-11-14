package gitx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMainWorktreeFromRepoRoot(t *testing.T) {
	r := repo(t)
	want, err := filepath.EvalSymlinks(r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := MainWorktree(r)
	if err != nil {
		t.Fatalf("MainWorktree(root): %v", err)
	}
	if got != want {
		t.Fatalf("MainWorktree(root) = %q, want %q", got, want)
	}
}

func TestMainWorktreeFromSubdirectory(t *testing.T) {
	r := repo(t)
	sub := filepath.Join(r, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := MainWorktree(sub)
	if err != nil {
		t.Fatalf("MainWorktree(subdir): %v", err)
	}
	if got != want {
		t.Fatalf("MainWorktree(subdir) = %q, want %q", got, want)
	}
}

func TestMainWorktreeFromAddedWorktree(t *testing.T) {
	r := repo(t)
	wt := filepath.Join(t.TempDir(), "ticket")
	if err := AddWorktree(r, wt, "ticket-main-wt", "main"); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := MainWorktree(wt)
	if err != nil {
		t.Fatalf("MainWorktree(worktree): %v", err)
	}
	if got != want {
		t.Fatalf("MainWorktree(worktree) = %q, want the main checkout %q", got, want)
	}
}

func TestMainWorktreeThroughSymlink(t *testing.T) {
	r := repo(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(r, link); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := MainWorktree(link)
	if err != nil {
		t.Fatalf("MainWorktree(symlink): %v", err)
	}
	if got != want {
		t.Fatalf("MainWorktree(symlink) = %q, want the resolved checkout %q", got, want)
	}
}

func TestMainWorktreeNotAGitDirectory(t *testing.T) {
	if _, err := MainWorktree(t.TempDir()); err == nil {
		t.Fatal("MainWorktree of a directory outside any repository: want an error")
	}
}

func TestMainWorktreeEmptyDirectory(t *testing.T) {
	if _, err := MainWorktree(""); err == nil {
		t.Fatal("MainWorktree(\"\"): want an error")
	}
}
