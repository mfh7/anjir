package gitx

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-b", "main")
	git(t, dir, "config", "user.name", "Test")
	git(t, dir, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "file.txt")
	git(t, dir, "commit", "-m", "base")
	return dir
}

func TestWorktreeLandDiffstatAndRemove(t *testing.T) {
	r := repo(t)
	wt := filepath.Join(t.TempDir(), "nested", "worktree")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	if got, err := CurrentBranch(wt); err != nil || got != "ticket" {
		t.Fatalf("CurrentBranch = %q, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(wt, "file.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wt, "add", "file.txt")
	git(t, wt, "commit", "-m", "change")
	stat, err := DiffStat(r, "main", "ticket")
	if err != nil || !strings.Contains(stat, "file.txt") {
		t.Fatalf("DiffStat = %q, %v", stat, err)
	}
	if err := Land(r, "ticket", "main", "T-5: land"); err != nil {
		t.Fatal(err)
	}
	if got := git(t, r, "log", "-1", "--pretty=%s"); got != "T-5: land" {
		t.Fatalf("land commit subject = %q", got)
	}
	if err := RemoveWorktree(r, wt, "ticket"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatalf("worktree still exists: %v", err)
	}
	if _, err := run(r, "show-ref", "--verify", "refs/heads/ticket"); err == nil {
		t.Fatal("branch still exists")
	}
	if clean, err := Clean(r); err != nil || !clean {
		t.Fatalf("Clean = %v, %v", clean, err)
	}
}

// TestRemoveWorktreeCrashBetweenSteps: a land cleanup resumed after the
// worktree was removed deletes the branch, a stat error keeps the branch, and
// a failing branch lookup stays an error.
func TestRemoveWorktreeCrashBetweenSteps(t *testing.T) {
	t.Run("worktree already gone", func(t *testing.T) {
		r := repo(t)
		wt := filepath.Join(t.TempDir(), "wt")
		if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
			t.Fatal(err)
		}
		git(t, r, "worktree", "remove", "--force", wt)

		if err := RemoveWorktree(r, wt, "ticket"); err != nil {
			t.Fatalf("RemoveWorktree after the worktree was removed: %v", err)
		}
		if _, err := run(r, "show-ref", "--verify", "refs/heads/ticket"); err == nil {
			t.Fatal("branch ticket still exists after RemoveWorktree")
		}
		if err := RemoveWorktree(r, wt, "ticket"); err != nil {
			t.Fatalf("RemoveWorktree with the branch already absent: %v", err)
		}
	})

	t.Run("stat error keeps the branch", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows reports a plain file where a folder is expected as not found")
		}
		r := repo(t)
		git(t, r, "branch", "ticket", "main")
		plain := filepath.Join(t.TempDir(), "plain")
		if err := os.WriteFile(plain, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(plain, "sub")

		if err := RemoveWorktree(r, dir, "ticket"); err == nil {
			t.Fatal("RemoveWorktree under a plain file: want a stat error, got nil")
		}
		if _, err := Head(r, "ticket"); err != nil {
			t.Fatalf("branch ticket was deleted after a stat error: %v", err)
		}
	})

	t.Run("failing branch lookup", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows cannot start a shell script by name")
		}
		r := repo(t)
		dir := filepath.Join(t.TempDir(), "missing")
		bin := t.TempDir()
		script := "#!/bin/sh\ncase \"$1\" in\nrev-parse) echo 'fatal: cannot read objects: Permission denied' >&2; exit 128;;\nesac\nexit 0\n"
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)

		err := RemoveWorktree(r, dir, "ticket")
		if err == nil || !strings.Contains(err.Error(), "Permission denied") {
			t.Fatalf("RemoveWorktree with a failing branch lookup = %v, want the lookup failure", err)
		}
	})
}

func TestLandNothingToLand(t *testing.T) {
	r := repo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	if err := Land(r, "ticket", "main", "empty"); !errors.Is(err, ErrNothingToLand) {
		t.Fatalf("Land error = %v, want ErrNothingToLand", err)
	}
	if clean, err := Clean(r); err != nil || !clean {
		t.Fatalf("Clean = %v, %v", clean, err)
	}
}

func TestLandConflictLeavesRepoClean(t *testing.T) {
	r := repo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "file.txt"), []byte("branch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wt, "add", "file.txt")
	git(t, wt, "commit", "-m", "branch")
	if err := os.WriteFile(filepath.Join(r, "file.txt"), []byte("base changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", "file.txt")
	git(t, r, "commit", "-m", "base change")
	if err := Land(r, "ticket", "main", "conflict"); err == nil || !strings.Contains(err.Error(), "conflict") {
		t.Fatalf("Land error = %v, want conflict", err)
	}
	if clean, err := Clean(r); err != nil || !clean {
		t.Fatalf("Clean = %v, %v", clean, err)
	}
}

func TestCommitAll(t *testing.T) {
	r := repo(t)
	if err := os.WriteFile(filepath.Join(r, ".gitignore"), []byte("*.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", ".gitignore")
	git(t, r, "commit", "-m", "ignore logs")

	if made, err := CommitAll(r, "nothing"); err != nil || made {
		t.Fatalf("clean tree: made=%v err=%v, want false nil", made, err)
	}

	if err := os.WriteFile(filepath.Join(r, "new.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r, "file.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r, "debug.log"), []byte("noise\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	made, err := CommitAll(r, "worker changes")
	if err != nil || !made {
		t.Fatalf("dirty tree: made=%v err=%v, want true nil", made, err)
	}
	files := git(t, r, "show", "--name-only", "--pretty=format:", "HEAD")
	if !strings.Contains(files, "new.txt") || !strings.Contains(files, "file.txt") || strings.Contains(files, "debug.log") {
		t.Fatalf("committed files = %q, want new.txt and file.txt but not the ignored log", files)
	}
	if clean, err := Clean(r); err != nil || !clean {
		t.Fatalf("tree not clean after CommitAll: %v %v", clean, err)
	}
	if made, err := CommitAll(r, "again"); err != nil || made {
		t.Fatalf("second call: made=%v err=%v, want false nil", made, err)
	}
}

// bareRemote makes a bare repository next to repo, adds it as origin and
// returns its path.
func bareRemote(t *testing.T, dir string) string {
	t.Helper()
	remote := filepath.Join(t.TempDir(), "remote.git")
	git(t, filepath.Dir(remote), "init", "--bare", "-b", "main", remote)
	git(t, dir, "remote", "add", "origin", remote)
	return remote
}

func TestHead(t *testing.T) {
	dir := repo(t)
	want := git(t, dir, "rev-parse", "HEAD")
	got, err := Head(dir, "main")
	if err != nil || got != want || len(got) != 40 {
		t.Fatalf("Head = %q, %v; want %q", got, err, want)
	}
	if _, err := Head(dir, "nope"); err == nil {
		t.Error("Head of a missing branch: no error")
	}
}

// TestPushFastForwardOnly: a push to the temp bare remote moves it, and a
// remote that moved on refuses with ErrNotFastForward and keeps its commit.
func TestPushFastForwardOnly(t *testing.T) {
	dir := repo(t)
	remote := bareRemote(t, dir)
	if err := Push(dir, "origin", "main"); err != nil {
		t.Fatalf("Push: %v", err)
	}
	head := git(t, dir, "rev-parse", "HEAD")
	if got := git(t, remote, "rev-parse", "main"); got != head {
		t.Fatalf("remote main = %s, want %s", got, head)
	}

	other := filepath.Join(t.TempDir(), "other")
	git(t, filepath.Dir(other), "clone", "-b", "main", remote, other)
	git(t, other, "config", "user.name", "Test")
	git(t, other, "config", "user.email", "test@example.com")
	git(t, other, "commit", "--allow-empty", "-m", "moved on")
	git(t, other, "push", "origin", "main")
	moved := git(t, remote, "rev-parse", "main")

	git(t, dir, "commit", "--allow-empty", "-m", "local")
	err := Push(dir, "origin", "main")
	if !errors.Is(err, ErrNotFastForward) {
		t.Fatalf("Push error = %v, want ErrNotFastForward", err)
	}
	if got := git(t, remote, "rev-parse", "main"); got != moved {
		t.Errorf("remote main = %s, want it left at %s", got, moved)
	}
}

// TestPushRefusesRemoteOutsideTemp: inside a test a network URL or a path
// outside the temp directory is refused before git runs.
func TestPushRefusesRemoteOutsideTemp(t *testing.T) {
	dir := repo(t)
	for _, url := range []string{"https://example.invalid/x.git", "git@example.invalid:x.git", "relative/path.git", "/etc/not-temp.git"} {
		git(t, dir, "remote", "add", "bad", url)
		err := Push(dir, "bad", "main")
		if err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Errorf("Push to %q: error = %v, want a refusal", url, err)
		}
		git(t, dir, "remote", "remove", "bad")
	}
}
