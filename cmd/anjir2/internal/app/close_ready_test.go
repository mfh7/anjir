package app

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/scratch"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// readyRepoGit runs a git command in dir and fails the test on an error.
func readyRepoGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// readyTaskFixture builds a repository with a ready task that holds a real
// worktree on its own branch, the way a run leaves it.
func readyTaskFixture(t *testing.T) (repo, id, wt string) {
	t.Helper()
	repo = t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	wtRoot := filepath.Join(repo, ".anjir2", "worktrees")
	toml := "test_cmd = \"true\"\nworktrees_dir = " + testenv.Quote(wtRoot) + "\n"
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	readyRepoGit(t, repo, "init", "-b", "main")
	readyRepoGit(t, repo, "config", "user.name", "Test")
	readyRepoGit(t, repo, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(repo, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	readyRepoGit(t, repo, "add", "base.txt")
	readyRepoGit(t, repo, "commit", "-m", "base")

	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	defer l.Close()
	id, err = l.NewTask("Ready work", "one-shot", "t/ready")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	wt = filepath.Join(wtRoot, id)
	readyRepoGit(t, repo, "worktree", "add", "-b", "anjir2/"+id, wt, "main")
	if err := l.SetTaskRequest(id, "{}", wt); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	if err := l.SetBranch(id, "anjir2/"+id); err != nil {
		t.Fatalf("SetBranch: %v", err)
	}
	if err := l.SetStatus(id, "ready"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	if _, err := scratch.Create(repo, id); err != nil {
		t.Fatalf("scratch.Create: %v", err)
	}
	return repo, id, wt
}

// TestCloseReadyTaskRemovesItsWork pins that closing a ready task removes the
// worktree and the branch without asking (GitHub #45 stage 2, D-2856(a): the
// own closed ticket is the manager's leftover to clean; the old keep-for-the-
// user rule is dropped — a user who wants the work keeps the task ready or
// lands it with close --landed first) and removes the scratch folder like a
// closed stopped task.
func TestCloseReadyTaskRemovesItsWork(t *testing.T) {
	repo, id, wt := readyTaskFixture(t)
	var stderr bytes.Buffer
	if err := New(Opts{Stderr: &stderr}).Close(repo, id, "user closed it"); err != nil {
		t.Fatalf("Close: %v", err)
	}

	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "closed" {
		t.Fatalf("status = %q, want closed", task.Status)
	}
	if _, err := os.Stat(wt); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("worktree %s still exists (stat: %v), want it removed", wt, err)
	}
	verify := exec.Command("git", "rev-parse", "--verify", "--quiet", "anjir2/"+id)
	verify.Dir = repo
	if out, err := verify.Output(); err == nil && strings.TrimSpace(string(out)) != "" {
		t.Fatalf("branch anjir2/%s still exists at %s, want it deleted", id, out)
	}
	if _, err := os.Stat(scratch.Dir(repo, id)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("scratch dir = %v, want it removed like a closed stopped task's", err)
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var closes []string
	for _, ev := range events {
		if ev.Kind == "close" {
			closes = append(closes, ev.Line)
		}
	}
	if len(closes) != 1 || closes[0] != "user closed it" {
		t.Fatalf("close events = %q, want one with the reason", closes)
	}
}

// TestCloseWithCauseRefusesReady pins that --cause stays a stopped-task command:
// a ready task is refused and nothing changes.
func TestCloseWithCauseRefusesReady(t *testing.T) {
	repo, id, _ := readyTaskFixture(t)
	err := New(Opts{}).CloseWithCause(repo, id, "scope", "why")
	if err == nil {
		t.Fatal("CloseWithCause on a ready task succeeded; want a refusal")
	}
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "ready" {
		t.Fatalf("status = %q, want ready (the refusal changes nothing)", task.Status)
	}
}
