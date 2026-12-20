package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// wtLeftoverRepo builds a git repository with .anjir2 and a project.toml whose
// worktrees_dir is the given root (GitHub #45 stage 2).
func wtLeftoverRepo(t *testing.T, worktrees string) string {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if filepath.IsAbs(worktrees) {
		if err := os.MkdirAll(worktrees, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	toml := fmt.Sprintf("test_cmd = \"true\"\nworktrees_dir = %q\n", worktrees)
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
	return repo
}

// wtLeftoverTask makes a task in the given status with a real worktree under
// dir on its own t/<n>- branch, the way a run leaves it: the ledger stores the
// branch and the request carries the worktree path.
func wtLeftoverTask(t *testing.T, l *ledger.Ledger, repo, dir, status string) (id, branch string) {
	t.Helper()
	var err error
	id, err = l.NewTask("Leftover work", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	branch = "t/" + strings.TrimPrefix(id, "T-") + "-work"
	if err := l.SetBranch(id, branch); err != nil {
		t.Fatal(err)
	}
	readyRepoGit(t, repo, "worktree", "add", "-b", branch, dir, "main")
	if err := l.SetTaskRequest(id, "{}", dir); err != nil {
		t.Fatal(err)
	}
	if status != "open" {
		if err := l.SetStatus(id, status); err != nil {
			t.Fatal(err)
		}
	}
	return id, branch
}

// wtBranchGone reports whether repo no longer has the branch.
func wtBranchGone(t *testing.T, repo, branch string) bool {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", "--verify", "--quiet", branch)
	cmd.Dir = repo
	out, err := cmd.Output()
	return err != nil || strings.TrimSpace(string(out)) == ""
}

// wtLedger opens the repository's ledger and closes it when the test ends.
func wtLedger(t *testing.T, repo string) *ledger.Ledger {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// TestCloseStoppedTaskRemovesWorktreeAndBranch: anjir2 close of a stopped task
// removes its worktree and its branch without asking, past the reaped orphans
// and the removed scratch folder (GitHub #45 stage 2, D-2856(a)).
func TestCloseStoppedTaskRemovesWorktreeAndBranch(t *testing.T) {
	root := filepath.Join(t.TempDir(), "wt")
	repo := wtLeftoverRepo(t, root)
	l := wtLedger(t, repo)
	id, branch := wtLeftoverTask(t, l, repo, filepath.Join(root, "T-1"), "stopped")
	var stderr bytes.Buffer
	if err := New(Opts{Stderr: &stderr, Herdr: failRunner{t}}).Close(repo, id, "user closed it"); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "T-1")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worktree still exists (stat: %v), want it removed", err)
	}
	if !wtBranchGone(t, repo, branch) {
		t.Errorf("branch %s still exists, want it deleted", branch)
	}
	if want := "worktree and branch " + branch + " removed"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want it to name the removal", stderr.String())
	}
}

// TestCloseTicketWorkKeepsWorkOutsideTheRails: a stored worktree path outside
// the project's worktrees dir is never removed: the rail holds and the close
// still succeeds with one warning.
func TestCloseTicketWorkKeepsWorkOutsideTheRails(t *testing.T) {
	root := filepath.Join(t.TempDir(), "wt")
	repo := wtLeftoverRepo(t, root)
	outside := filepath.Join(t.TempDir(), "elsewhere")
	l := wtLedger(t, repo)
	id, branch := wtLeftoverTask(t, l, repo, outside, "stopped")
	var stderr bytes.Buffer
	if err := New(Opts{Stderr: &stderr, Herdr: failRunner{t}}).Close(repo, id, "user closed it"); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Errorf("worktree outside the rails was removed (stat: %v)", err)
	}
	if wtBranchGone(t, repo, branch) {
		t.Errorf("branch %s of an off-rail worktree was deleted", branch)
	}
	if want := "outside " + root + "; left in place"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want the outside-rails warning %q", stderr.String(), want)
	}
}

// TestCloseWithoutStoredWorktreeIsSilent: a ticket the ledger never gave a
// worktree path is closed as before, with no worktree line at all.
func TestCloseWithoutStoredWorktreeIsSilent(t *testing.T) {
	root := filepath.Join(t.TempDir(), "wt")
	repo := wtLeftoverRepo(t, root)
	l := wtLedger(t, repo)
	id, err := l.NewTask("No worktree", "one-shot", "t/1-none")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if err := New(Opts{Stderr: &stderr, Herdr: failRunner{t}}).Close(repo, id, "user closed it"); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if strings.Contains(stderr.String(), "worktree") {
		t.Errorf("stderr = %q, want no worktree line", stderr.String())
	}
}

// TestCleanRemovesFinishedWorktreesAndKeepsTheRest: anjir2 clean removes the
// worktrees and branches of the done and closed tasks a crash left behind and
// keeps everything else: a stopped task holds its worktree for a continue, and
// a folder under the worktrees root that no ledger row names stays untouched.
func TestCleanRemovesFinishedWorktreesAndKeepsTheRest(t *testing.T) {
	root := filepath.Join(t.TempDir(), "wt")
	repo := wtLeftoverRepo(t, root)
	l := wtLedger(t, repo)
	_, doneBranch := wtLeftoverTask(t, l, repo, filepath.Join(root, "T-1"), "done")
	_, closedBranch := wtLeftoverTask(t, l, repo, filepath.Join(root, "T-2"), "closed")
	_, stoppedBranch := wtLeftoverTask(t, l, repo, filepath.Join(root, "T-3"), "stopped")
	stray := filepath.Join(root, "b-stray")
	if err := os.MkdirAll(stray, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Opts{Herdr: failRunner{t}}).Clean(context.Background(), repo, ""); err != nil {
		t.Fatalf("Clean: %v", err)
	}
	for _, dir := range []string{filepath.Join(root, "T-1"), filepath.Join(root, "T-2")} {
		if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("finished task worktree %s still exists (stat: %v), want it removed", dir, err)
		}
	}
	for _, branch := range []string{doneBranch, closedBranch} {
		if !wtBranchGone(t, repo, branch) {
			t.Errorf("finished task branch %s still exists, want it deleted", branch)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "T-3")); err != nil {
		t.Errorf("stopped task worktree was removed (stat: %v)", err)
	}
	if wtBranchGone(t, repo, stoppedBranch) {
		t.Errorf("stopped task branch %s was deleted", stoppedBranch)
	}
	if _, err := os.Stat(stray); err != nil {
		t.Errorf("folder no ledger row names was removed (stat: %v)", err)
	}
}

// TestCloseSupersededRemovesWorktreeAndBranch: the superseded close of a
// stopped task removes its worktree and branch like any own closed ticket.
func TestCloseSupersededRemovesWorktreeAndBranch(t *testing.T) {
	root := filepath.Join(t.TempDir(), "wt")
	repo := wtLeftoverRepo(t, root)
	l := wtLedger(t, repo)
	prevID, prevBranch := wtLeftoverTask(t, l, repo, filepath.Join(root, "T-1"), "stopped")
	cur, err := l.NewTask("The landing", "one-shot", "t/2-new")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(cur, "done"); err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(cur, "supersedes", prevID); err != nil {
		t.Fatal(err)
	}
	New(Opts{Herdr: failRunner{t}}).closeSuperseded(l, repo, cur)
	if _, err := os.Stat(filepath.Join(root, "T-1")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("superseded worktree still exists (stat: %v), want it removed", err)
	}
	if !wtBranchGone(t, repo, prevBranch) {
		t.Errorf("superseded branch %s still exists, want it deleted", prevBranch)
	}
}

// TestCloseWithCauseRemovesWorktreeAndBranch pins the positive cause-close
// cleanup: CloseWithCause accepts only a stopped task, and its close removes
// the ticket's own worktree and branch.
func TestCloseWithCauseRemovesWorktreeAndBranch(t *testing.T) {
	root := filepath.Join(t.TempDir(), "wt")
	repo := wtLeftoverRepo(t, root)
	l := wtLedger(t, repo)
	id, branch := wtLeftoverTask(t, l, repo, filepath.Join(root, "T-1"), "stopped")
	if err := New(Opts{Herdr: failRunner{t}}).CloseWithCause(repo, id, "outside", "parked"); err != nil {
		t.Fatalf("CloseWithCause: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "T-1")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worktree still exists (stat: %v), want it removed", err)
	}
	if !wtBranchGone(t, repo, branch) {
		t.Errorf("branch %s still exists, want it deleted", branch)
	}
}

// TestCloseHandLandRemovesWorktreeAndBranch pins the positive hand-land
// cleanup: close --landed marks the task done and removes its worktree and
// branch like any finished own ticket.
func TestCloseHandLandRemovesWorktreeAndBranch(t *testing.T) {
	root := filepath.Join(t.TempDir(), "wt")
	repo := wtLeftoverRepo(t, root)
	l := wtLedger(t, repo)
	id, branch := wtLeftoverTask(t, l, repo, filepath.Join(root, "T-1"), "ready")
	sha := readyRepoGit(t, repo, "rev-parse", "HEAD")
	if _, err := New(Opts{Herdr: failRunner{t}}).CloseLanded(repo, id, sha, "landed by hand"); err != nil {
		t.Fatalf("CloseLanded: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "T-1")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worktree still exists (stat: %v), want it removed", err)
	}
	if !wtBranchGone(t, repo, branch) {
		t.Errorf("branch %s still exists, want it deleted", branch)
	}
}

// TestRemoveTicketWorkSymlinkAndTraversal: a stored path resolving OUT of the
// worktrees dir (symlink to elsewhere, ../ traversal) is refused with a warning;
// the real folder and branch stay.
func TestRemoveTicketWorkSymlinkAndTraversal(t *testing.T) {
	root := filepath.Join(t.TempDir(), "wt")
	repo := wtLeftoverRepo(t, root)
	l := wtLedger(t, repo)
	real := filepath.Join(t.TempDir(), "real")
	linkID, linkBranch := wtLeftoverTask(t, l, repo, real, "stopped")
	link := filepath.Join(root, "T-1-link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := l.SetTaskRequest(linkID, "{}", link); err != nil {
		t.Fatal(err)
	}
	// (b) lives one level ABOVE the worktrees dir, stored via a ..-path.
	escapedDir := filepath.Join(root, "..", "escaped")
	escaped, escBranch := wtLeftoverTask(t, l, repo, filepath.Clean(escapedDir), "stopped")
	if err := l.SetTaskRequest(escaped, "{}", escapedDir); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	a := New(Opts{Stderr: &stderr, Herdr: failRunner{t}})
	if err := a.Close(repo, linkID, "closed"); err != nil {
		t.Fatalf("Close(link): %v", err)
	}
	if err := a.Close(repo, escaped, "closed"); err != nil {
		t.Fatalf("Close(escaped): %v", err)
	}
	if _, err := os.Stat(real); err != nil {
		t.Errorf("symlink target was removed (stat: %v)", err)
	}
	if wtBranchGone(t, repo, linkBranch) {
		t.Errorf("branch %s of a symlinked worktree was deleted", linkBranch)
	}
	if _, err := os.Stat(escapedDir); err != nil {
		t.Errorf("traversal worktree was removed (stat: %v)", err)
	}
	if wtBranchGone(t, repo, escBranch) {
		t.Errorf("branch %s of a traversal worktree was deleted", escBranch)
	}
	if n := strings.Count(stderr.String(), "left in place"); n != 2 {
		t.Errorf("stderr = %q, want two outside warnings", stderr.String())
	}
}

// TestCloseRetriesBranchWhenWorktreeDirMissing: a partial earlier removal (the
// directory gone, the branch delete failed) is not stranded: the next close
// finds no directory and still deletes the leftover branch.
func TestCloseRetriesBranchWhenWorktreeDirMissing(t *testing.T) {
	root := filepath.Join(t.TempDir(), "wt")
	repo := wtLeftoverRepo(t, root)
	l := wtLedger(t, repo)
	id, branch := wtLeftoverTask(t, l, repo, filepath.Join(root, "T-1"), "stopped")
	if err := os.RemoveAll(filepath.Join(root, "T-1")); err != nil {
		t.Fatal(err)
	}
	if err := New(Opts{Herdr: failRunner{t}}).Close(repo, id, "closed"); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !wtBranchGone(t, repo, branch) {
		t.Errorf("leftover branch %s survived the retry, want it deleted", branch)
	}
}

// TestCloseTicketWorkRelativeConfiguredRootRemoves: a hand-configured
// relative worktrees_dir resolves against the repository; the flow-stored
// absolute path under it is proven owned and removed.
func TestCloseTicketWorkRelativeConfiguredRootRemoves(t *testing.T) {
	repo := wtLeftoverRepo(t, ".anjir2/worktrees")
	root := filepath.Join(repo, ".anjir2", "worktrees")
	l := wtLedger(t, repo)
	id, branch := wtLeftoverTask(t, l, repo, filepath.Join(root, "T-1"), "stopped")
	if err := New(Opts{Herdr: failRunner{t}}).Close(repo, id, "closed"); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "T-1")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worktree still exists (stat: %v), want it removed", err)
	}
	if !wtBranchGone(t, repo, branch) {
		t.Errorf("branch %s still exists, want it deleted", branch)
	}
}

// TestCloseDanglingSymlinkIsLeftInPlace: a dangling symlink directly under
// the root is still a symlink, so the missing-directory branch retry does not
// run: the branch stays and the outside warning prints.
func TestCloseDanglingSymlinkIsLeftInPlace(t *testing.T) {
	root := filepath.Join(t.TempDir(), "wt")
	repo := wtLeftoverRepo(t, root)
	l := wtLedger(t, repo)
	real := filepath.Join(t.TempDir(), "real")
	id, branch := wtLeftoverTask(t, l, repo, real, "stopped")
	link := filepath.Join(root, "T-1-link")
	if err := os.Symlink(filepath.Join(real, "gone"), link); err != nil {
		t.Fatal(err)
	}
	if err := l.SetTaskRequest(id, "{}", link); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if err := New(Opts{Stderr: &stderr, Herdr: failRunner{t}}).Close(repo, id, "closed"); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if wtBranchGone(t, repo, branch) {
		t.Errorf("branch %s of a dangling symlink was deleted", branch)
	}
	if want := "outside " + root + "; left in place"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want the outside-rails warning %q", stderr.String(), want)
	}
}

// finPaneFake closes every pane but fail; a layout read shows one pane.
type finPaneFake struct{ fail string }

func (f finPaneFake) Run(_ context.Context, args ...string) (string, error) {
	if len(args) >= 3 && args[0] == "pane" && args[1] == "layout" {
		return `{"result":{"layout":{"panes":[{"pane_id":"` + args[3] + `","rect":{"x":0,"y":0,"width":100,"height":100}}]}}}`, nil
	}
	if len(args) >= 3 && args[0] == "pane" && args[1] == "close" && args[2] == f.fail {
		return "", errors.New("herdr down")
	}
	return "", nil
}

// TestCleanFailedPaneCloseKeepsWorktree: a task whose pane close failed still
// holds a live tree, so clean leaves its worktree and branch; the task whose
// pane closed loses both.
func TestCleanFailedPaneCloseKeepsWorktree(t *testing.T) {
	root := filepath.Join(t.TempDir(), "wt")
	repo := wtLeftoverRepo(t, root)
	l := wtLedger(t, repo)
	failID, failBranch := wtLeftoverTask(t, l, repo, filepath.Join(root, "T-1"), "done")
	okID, okBranch := wtLeftoverTask(t, l, repo, filepath.Join(root, "T-2"), "done")
	if _, err := l.StartRun(failID, "worker", "pi", "", "pane-1", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := l.StartRun(okID, "worker", "pi", "", "pane-2", ""); err != nil {
		t.Fatal(err)
	}
	f := finPaneFake{fail: "pane-1"}
	if _, err := New(Opts{Herdr: f}).Clean(context.Background(), repo, ""); err == nil {
		t.Fatal("Clean: the failed close must be in the returned error")
	}
	if _, err := os.Stat(filepath.Join(root, "T-1")); err != nil {
		t.Errorf("worktree of a task whose pane close failed was removed (stat: %v)", err)
	}
	if wtBranchGone(t, repo, failBranch) {
		t.Errorf("branch %s of a task whose pane close failed was deleted", failBranch)
	}
	if _, err := os.Stat(filepath.Join(root, "T-2")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worktree of the closed task still exists (stat: %v), want it removed", err)
	}
	if !wtBranchGone(t, repo, okBranch) {
		t.Errorf("branch %s of the closed task still exists, want it deleted", okBranch)
	}
}
