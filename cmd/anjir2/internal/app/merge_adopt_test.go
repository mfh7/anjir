package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// midMergeCheckout leaves repo mid-merge on a branch it returns: both sides
// changed conf.txt and half.txt, the branch also added newup.txt, and the merge
// of the branch stops on conflicts. The user resolved and staged conf.txt and
// wrote half.txt without staging it, so half.txt stays unmerged with the user's
// bytes on disk.
func midMergeCheckout(t *testing.T, repo string) (up string) {
	t.Helper()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("conf.txt", "base\n")
	write("half.txt", "base\n")
	commitAll(t, repo, "merge base")

	git(t, repo, "checkout", "-b", "up")
	write("conf.txt", "up\n")
	write("half.txt", "up\n")
	write("newup.txt", "new\n")
	commitAll(t, repo, "up work")
	up = git(t, repo, "rev-parse", "HEAD")

	git(t, repo, "checkout", "main")
	write("conf.txt", "main\n")
	write("half.txt", "main\n")
	commitAll(t, repo, "main work")

	if !gitFails(t, repo, "merge", "--no-ff", "--no-commit", "up") {
		t.Fatal("merge --no-commit up did not conflict")
	}
	write("conf.txt", "resolved\n")
	git(t, repo, "add", "conf.txt")
	write("half.txt", "half typed\n")
	return up
}

// TestRunAdoptsMidMergeCheckout: run adopts the main checkout's half-finished
// merge on the requested commit instead of refusing it. At the writer start the
// main checkout is clean with no MERGE_HEAD, and the task worktree holds the
// merge: MERGE_HEAD, the user's conf.txt in its index, and half.txt unmerged
// with the user's bytes on disk. The writer concludes the merge, and the landing
// brings the merge into main.
func TestRunAdoptsMidMergeCheckout(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	a, f, repo := readyRepo(t)
	if err := a.Set(repo, "worker.harness", "pi"); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(repo, "worker.model", "test/model"); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(repo, "worker.effort", "low"); err != nil {
		t.Fatal(err)
	}
	up := midMergeCheckout(t, repo)

	started := false
	f.onRun = func(cwd, cmd string) {
		started = true
		if !gitFails(t, repo, "rev-parse", "-q", "--verify", "MERGE_HEAD") {
			t.Error("the main checkout still holds MERGE_HEAD at the writer start")
		}
		if got := git(t, repo, "status", "--porcelain"); got != "" {
			t.Errorf("main checkout status = %q at the writer start, want empty", got)
		}
		if head := git(t, cwd, "rev-parse", "-q", "--verify", "MERGE_HEAD"); head != up {
			t.Errorf("worktree MERGE_HEAD = %q, want %s", head, up)
		}
		if got := git(t, cwd, "show", ":conf.txt"); got != "resolved" {
			t.Errorf("worktree index conf.txt = %q, want resolved", got)
		}
		if git(t, cwd, "ls-files", "-u", "--", "half.txt") == "" {
			t.Error("half.txt is not unmerged in the worktree index")
		}
		if data, err := os.ReadFile(filepath.Join(cwd, "half.txt")); err != nil || string(data) != "half typed\n" {
			t.Errorf("worktree half.txt = %q, %v; want the user's bytes", data, err)
		}

		if err := os.WriteFile(filepath.Join(cwd, "half.txt"), []byte("done\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, cwd, "add", "half.txt")
		git(t, cwd, "commit", "--no-edit")
		workerCommitsAndReports(t, a, repo)(cwd, cmd)
	}

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Adopt", Prompt: "finish the merge", MergeSHA: up})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !started {
		t.Fatal("the writer never started")
	}
	task, err := openLedger(t, repo).Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "done" {
		t.Errorf("status = %q, want done", task.Status)
	}
	for name, want := range map[string]string{"conf.txt": "resolved\n", "half.txt": "done\n", "newup.txt": "new\n"} {
		data, err := os.ReadFile(filepath.Join(repo, name))
		if err != nil || string(data) != want {
			t.Errorf("main %s = %q, %v; want %q", name, data, err, want)
		}
	}
	if gitFails(t, repo, "merge-base", "--is-ancestor", up, "HEAD") {
		t.Errorf("%s is not an ancestor of main's HEAD; want the merge landed", up)
	}
}
