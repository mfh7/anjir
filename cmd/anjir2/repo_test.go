package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// requireGit skips a test when the git CLI is not on PATH.
func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
}

// addWorktree makes a detached linked worktree of repo and returns its path.
func addWorktree(t *testing.T, repo string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "linked")
	git(t, repo, "worktree", "add", "-q", "--detach", dir)
	return dir
}

// copyTree copies src to dst, keeping the .git file that points at the repo.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if d.Type()&fs.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatalf("copy %s: %v", src, err)
	}
}

// TestRepoRootMainWorktree: the main worktree and a subdirectory of it both
// return the repository path.
func TestRepoRootMainWorktree(t *testing.T) {
	requireGit(t)
	repo := initRepo(t)
	t.Chdir(repo)
	got, err := repoRoot()
	if err != nil {
		t.Fatalf("repoRoot: %v", err)
	}
	if !samePath(got, repo) {
		t.Errorf("repoRoot = %q, want %q", got, repo)
	}

	sub := filepath.Join(repo, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)
	got, err = repoRoot()
	if err != nil {
		t.Fatalf("repoRoot in subdirectory: %v", err)
	}
	if !samePath(got, repo) {
		t.Errorf("repoRoot in subdirectory = %q, want %q", got, repo)
	}
}

// TestRepoRootLinkedWorktree: a linked worktree returns the main path.
func TestRepoRootLinkedWorktree(t *testing.T) {
	requireGit(t)
	repo := initRepo(t)
	linked := addWorktree(t, repo)
	t.Chdir(linked)
	got, err := repoRoot()
	if err != nil {
		t.Fatalf("repoRoot: %v", err)
	}
	if !samePath(got, repo) {
		t.Errorf("repoRoot = %q, want %q", got, repo)
	}
}

// TestRepoRootRefusesCopy: a copy of a linked worktree is refused.
func TestRepoRootRefusesCopy(t *testing.T) {
	requireGit(t)
	repo := initRepo(t)
	linked := addWorktree(t, repo)
	copyDir := filepath.Join(t.TempDir(), "review-copy")
	copyTree(t, linked, copyDir)
	t.Chdir(copyDir)
	_, err := repoRoot()
	if err == nil {
		t.Fatal("repoRoot accepted a copy of a worktree")
	}
	if !strings.Contains(err.Error(), "not a worktree of the repository") {
		t.Errorf("error = %q, want the copy refusal", err)
	}
	if !strings.Contains(err.Error(), "fresh repository") {
		t.Errorf("error = %q, want the fresh repository hint", err)
	}
}

// TestRepoRootSymlinkedTemp: a repository reached through a symlink is not
// refused and names the same path as the real one.
func TestRepoRootSymlinkedTemp(t *testing.T) {
	requireGit(t)
	repo := initRepo(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(repo, link); err != nil {
		t.Skipf("symlink: %v", err)
	}
	t.Chdir(link)
	got, err := repoRoot()
	if err != nil {
		t.Fatalf("repoRoot through symlink: %v", err)
	}
	real, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	gotReal, err := filepath.EvalSymlinks(got)
	if err != nil {
		t.Fatal(err)
	}
	if gotReal != real {
		t.Errorf("repoRoot through symlink = %q, want %q", gotReal, real)
	}
}
