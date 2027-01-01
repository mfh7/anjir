package gitx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ontoFixture builds a repo with a base commit, an existing branch feature/x
// holding one own commit, and a task branch t/2-work holding one own commit
// forked from the same base, so the two diverged. It returns the repo, the
// base, the branch tip and the task tip.
func ontoFixture(t *testing.T) (r, base, targetTip, taskTip string) {
	t.Helper()
	r = repo(t)
	base = git(t, r, "rev-parse", "HEAD")
	git(t, r, "checkout", "-b", "feature/x")
	targetTip = commitOn(t, r, "carried.txt", "carried work")
	git(t, r, "checkout", "-b", "t/2-work", base)
	taskTip = commitOn(t, r, "task.txt", "task work")
	return r, base, targetTip, taskTip
}

// TestLandOntoBranchMerge: a diverged branch gains one merge commit on top;
// its parents are the old tip and the landed commit, the task's own commit
// keeps its sha, and main does not move. A retry answers the unchanged tip.
func TestLandOntoBranchMerge(t *testing.T) {
	r, base, targetTip, taskTip := ontoFixture(t)
	git(t, r, "checkout", "main")
	landed, err := LandOntoBranch(r, "feature/x", taskTip, "Merge t/2-work into feature/x")
	if err != nil {
		t.Fatalf("LandOntoBranch: %v", err)
	}
	if got := git(t, r, "rev-parse", "feature/x"); got != landed {
		t.Fatalf("branch tip = %s, want the returned %s", got, landed)
	}
	if got := git(t, r, "rev-list", "--parents", "-n", "1", landed); got != landed+" "+targetTip+" "+taskTip {
		t.Fatalf("parents = %q, want the old tip then the landed commit", got)
	}
	if got := git(t, r, "log", "--format=%s", "main..feature/x"); !strings.Contains(got, "add task.txt") || !strings.Contains(got, "add carried.txt") {
		t.Fatalf("branch commits = %q, want both own commits", got)
	}
	if got := git(t, r, "ls-tree", "--name-only", "feature/x"); !strings.Contains(got, "carried.txt") || !strings.Contains(got, "task.txt") {
		t.Fatalf("branch tree = %q, want both files", got)
	}
	if got := git(t, r, "rev-parse", "main"); got != base {
		t.Fatalf("main moved to %s, want %s", got, base)
	}
	again := git(t, r, "rev-parse", "feature/x")
	landed, err = LandOntoBranch(r, "feature/x", taskTip, "Merge t/2-work into feature/x")
	if err != nil || landed != again {
		t.Fatalf("retry LandOntoBranch = %s, %v, want the unchanged tip %s", landed, err, again)
	}
}

// TestLandOntoBranchFastForward: a branch sitting at an ancestor of the landed
// commit moves onto the commit itself.
func TestLandOntoBranchFastForward(t *testing.T) {
	r := repo(t)
	git(t, r, "checkout", "-b", "feature/x")
	forkTip := commitOn(t, r, "a.txt", "first")
	git(t, r, "checkout", "-b", "t/2-work", "feature/x")
	taskTip := commitOn(t, r, "b.txt", "second")
	git(t, r, "checkout", "main")
	landed, err := LandOntoBranch(r, "feature/x", taskTip, "Merge t/2-work into feature/x")
	if err != nil {
		t.Fatalf("LandOntoBranch: %v", err)
	}
	if landed != taskTip {
		t.Fatalf("landed = %s, want the task tip %s (a fast-forward, not a merge)", landed, taskTip)
	}
	if got := git(t, r, "rev-list", "--parents", "-n", "1", taskTip); got != taskTip+" "+forkTip {
		t.Fatalf("parents = %q, want one parent %s", got, forkTip)
	}
}

// TestLandOntoBranchConcurrentMove: a branch that moves between the landing's
// last read and its compare-and-set write is refused and keeps the tip the
// other writer set.
func TestLandOntoBranchConcurrentMove(t *testing.T) {
	r, _, _, taskTip := ontoFixture(t)
	git(t, r, "checkout", "main")
	git(t, r, "checkout", "-b", "other-tip", "feature/x")
	other := commitOn(t, r, "other.txt", "other work")
	git(t, r, "checkout", "main")
	ontoMoveHook = func(repo, branch string) {
		if _, err := run(repo, "update-ref", "refs/heads/"+branch, other); err != nil {
			t.Errorf("concurrent move: %v", err)
		}
	}
	t.Cleanup(func() { ontoMoveHook = nil })
	_, err := LandOntoBranch(r, "feature/x", taskTip, "Merge t/2-work into feature/x")
	if err == nil || !strings.Contains(err.Error(), "move the branch") {
		t.Fatalf("LandOntoBranch = %v, want the compare-and-set refusal", err)
	}
	if got := git(t, r, "rev-parse", "feature/x"); got != other {
		t.Fatalf("feature/x = %s, want the concurrent tip %s kept", got, other)
	}
}

// TestLandOntoBranchCheckoutAppeared: a worktree that checked the branch out
// during the landing makes the move revert to the captured tip, and the
// refusal names that worktree path.
func TestLandOntoBranchCheckoutAppeared(t *testing.T) {
	r, _, targetTip, taskTip := ontoFixture(t)
	git(t, r, "checkout", "main")
	wt := filepath.Join(t.TempDir(), "late-x")
	ontoPostScan = func(string, string) (string, bool, error) { return wt, true, nil }
	t.Cleanup(func() { ontoPostScan = worktreeCheckoutOf })
	_, err := LandOntoBranch(r, "feature/x", taskTip, "Merge t/2-work into feature/x")
	if err == nil || !strings.Contains(err.Error(), "checked out in "+wt) || !strings.Contains(err.Error(), "the move was reverted") {
		t.Fatalf("LandOntoBranch = %v, want the reverted-landing refusal naming %s", err, wt)
	}
	if got := git(t, r, "rev-parse", "feature/x"); got != targetTip {
		t.Fatalf("feature/x = %s, want the captured tip %s restored", got, targetTip)
	}
}

// TestLandOntoBranchScanError: a failed post-move scan reverts the move too,
// and when the revert fails as well the refusal names both facts and leaves
// the branch at the landed tip for by-hand work.
func TestLandOntoBranchScanError(t *testing.T) {
	t.Run("reverted on scan error", func(t *testing.T) {
		r, _, targetTip, taskTip := ontoFixture(t)
		git(t, r, "checkout", "main")
		ontoPostScan = func(string, string) (string, bool, error) { return "", false, errors.New("scan boom") }
		t.Cleanup(func() { ontoPostScan = worktreeCheckoutOf })
		_, err := LandOntoBranch(r, "feature/x", taskTip, "Merge t/2-work into feature/x")
		if err == nil || !strings.Contains(err.Error(), "re-checking the branch's worktrees failed") || !strings.Contains(err.Error(), "the move was reverted") {
			t.Fatalf("LandOntoBranch = %v, want the scan-error refusal with the reverted state", err)
		}
		if got := git(t, r, "rev-parse", "feature/x"); got != targetTip {
			t.Fatalf("feature/x = %s, want the captured tip %s restored", got, targetTip)
		}
	})
	t.Run("revert fails too", func(t *testing.T) {
		r, _, targetTip, taskTip := ontoFixture(t)
		git(t, r, "checkout", "main")
		ontoPostScan = func(string, string) (string, bool, error) { return "", false, errors.New("scan boom") }
		ontoRevert = func(string, string, string, string) (string, error) { return "", errors.New("revert boom") }
		t.Cleanup(func() {
			ontoPostScan = worktreeCheckoutOf
			ontoRevert = func(repo, ref, restore, current string) (string, error) {
				return runMerge(repo, "update-ref", ref, restore, current)
			}
		})
		_, err := LandOntoBranch(r, "feature/x", taskTip, "Merge t/2-work into feature/x")
		if err == nil || !strings.Contains(err.Error(), "scan boom") || !strings.Contains(err.Error(), "reverting the move failed") || !strings.Contains(err.Error(), "revert boom") || !strings.Contains(err.Error(), "work it out by hand") {
			t.Fatalf("LandOntoBranch = %v, want both facts and the by-hand advice", err)
		}
		got := git(t, r, "rev-parse", "feature/x")
		if !strings.Contains(err.Error(), "the branch is at "+got) {
			t.Fatalf("LandOntoBranch = %v, want the landed tip %s named as still in place", err, got)
		}
		if got == targetTip {
			t.Fatal("the landed tip was reverted although the revert failed, want it reported in place")
		}
		if want := got + " " + targetTip + " " + taskTip; git(t, r, "rev-list", "--parents", "-n", "1", got) != want {
			t.Fatalf("branch tip %s is not the landed merge commit; want parents %s %s", got, targetTip, taskTip)
		}
	})
}

// TestLandOntoBranchRefusals: a missing branch, an invalid branch name
// (exact refusal, checked before the commit id, revision forms included),
// a branch checked out in a worktree whose path git reported, a conflicting
// merge naming its paths (spaces included), and a non-object commit id are
// refused, and the branch never moves.
func TestLandOntoBranchRefusals(t *testing.T) {
	t.Run("missing branch", func(t *testing.T) {
		r, _, _, taskTip := ontoFixture(t)
		if _, err := LandOntoBranch(r, "feature/none", taskTip, "Merge t/2-work into feature/none"); !errors.Is(err, ErrBranchMissing) {
			t.Fatalf("LandOntoBranch = %v, want ErrBranchMissing", err)
		}
	})
	t.Run("invalid branch name", func(t *testing.T) {
		r, _, targetTip, taskTip := ontoFixture(t)
		before := git(t, r, "for-each-ref", "refs/heads")
		for _, name := range []string{"", "-bad", "HEAD", "a..b", "feature/x^0"} {
			_, err := LandOntoBranch(r, name, taskTip, "m")
			want := fmt.Sprintf("git branch: %q is not a valid branch name", name)
			if err == nil || err.Error() != want {
				t.Errorf("LandOntoBranch(%q) = %v, want the exact refusal %q", name, err, want)
			}
		}
		// rev-parse resolves feature/x^0 to feature/x's tip: without the name
		// guard this no-op case returns that tip as a landing success.
		if _, err := LandOntoBranch(r, "feature/x^0", targetTip, "m"); err == nil || err.Error() != `git branch: "feature/x^0" is not a valid branch name` {
			t.Errorf("LandOntoBranch with the captured tip as commit = %v, want the exact invalid-name refusal", err)
		}
		// The name is checked before the commit id: with both malformed the
		// error names the branch, not the id.
		_, err := LandOntoBranch(r, "-bad", "nothex", "m")
		if err == nil || err.Error() != `git branch: "-bad" is not a valid branch name` {
			t.Fatalf("LandOntoBranch bad name and bad id = %v, want the branch refusal before the id refusal", err)
		}
		if got := git(t, r, "for-each-ref", "refs/heads"); got != before {
			t.Fatalf("heads after the refusals = %q, want the unchanged %q", got, before)
		}
		if got := git(t, r, "rev-parse", "feature/x"); got != targetTip {
			t.Fatalf("feature/x moved to %s, want %s", got, targetTip)
		}
	})
	t.Run("checked out", func(t *testing.T) {
		r, _, targetTip, taskTip := ontoFixture(t)
		wt := filepath.Join(t.TempDir(), "checkout-x")
		git(t, r, "worktree", "add", wt, "feature/x")
		want, err := filepath.EvalSymlinks(wt)
		if err != nil {
			t.Fatal(err)
		}
		_, err = LandOntoBranch(r, "feature/x", taskTip, "Merge t/2-work into feature/x")
		if err == nil || !strings.Contains(err.Error(), "is checked out in "+filepath.ToSlash(want)) {
			t.Fatalf("LandOntoBranch = %v, want the checked-out refusal naming %s", err, filepath.ToSlash(want))
		}
		if got := git(t, r, "rev-parse", "feature/x"); got != targetTip {
			t.Fatalf("branch moved to %s, want %s", got, targetTip)
		}
	})
	t.Run("conflict", func(t *testing.T) {
		r, base, targetTip, _ := ontoFixture(t)
		git(t, r, "checkout", "-B", "t/3-work", base)
		other := commitOn(t, r, "carried.txt", "other work")
		git(t, r, "checkout", "main")
		_, err := LandOntoBranch(r, "feature/x", other, "Merge t/3-work into feature/x")
		if err == nil || !strings.Contains(err.Error(), "the merge conflicts in carried.txt: nothing was moved") {
			t.Fatalf("LandOntoBranch = %v, want the conflict refusal naming carried.txt alone", err)
		}
		if got := git(t, r, "rev-parse", "feature/x"); got != targetTip {
			t.Fatalf("branch moved to %s, want %s", got, targetTip)
		}
	})
	t.Run("conflict with spaces in the name", func(t *testing.T) {
		r := repo(t)
		if err := os.WriteFile(filepath.Join(r, "my file.txt"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, r, "add", "my file.txt")
		git(t, r, "commit", "-m", "base: my file.txt")
		fork := git(t, r, "rev-parse", "HEAD")
		git(t, r, "checkout", "-b", "feature/x")
		tipX := commitOn(t, r, "my file.txt", "ours")
		git(t, r, "checkout", "-B", "t/5-work", fork)
		theirs := commitOn(t, r, "my file.txt", "theirs")
		git(t, r, "checkout", "main")
		_, err := LandOntoBranch(r, "feature/x", theirs, "Merge t/5-work into feature/x")
		if err == nil || !strings.Contains(err.Error(), "the merge conflicts in my file.txt: nothing was moved") {
			t.Fatalf("LandOntoBranch = %v, want the conflict refusal naming my file.txt whole", err)
		}
		if got := git(t, r, "rev-parse", "feature/x"); got != tipX {
			t.Fatalf("branch moved to %s, want %s", got, tipX)
		}
	})
	t.Run("many conflicts list paths only", func(t *testing.T) {
		const total = 25
		var names []string
		for i := 0; i < total; i++ {
			names = append(names, fmt.Sprintf("c%02d.txt", i))
		}
		r := repo(t)
		git(t, r, "checkout", "-b", "feature/x")
		for _, n := range names {
			if err := os.WriteFile(filepath.Join(r, n), []byte("ours\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		git(t, r, "add", "-A")
		git(t, r, "commit", "-m", "ours")
		tipX := git(t, r, "rev-parse", "HEAD")
		git(t, r, "checkout", "-b", "t/6-work", "main")
		for _, n := range names {
			if err := os.WriteFile(filepath.Join(r, n), []byte("theirs\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		git(t, r, "add", "-A")
		git(t, r, "commit", "-m", "theirs")
		theirs := git(t, r, "rev-parse", "HEAD")
		git(t, r, "checkout", "main")
		_, err := LandOntoBranch(r, "feature/x", theirs, "Merge t/6-work into feature/x")
		want := fmt.Sprintf("the merge conflicts in %s, and %d more: nothing was moved", strings.Join(names[:20], ", "), total-20)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("LandOntoBranch = %v, want the capped path list %q", err, want)
		}
		for _, word := range []string{"CONFLICT", "Auto-merging"} {
			if strings.Contains(err.Error(), word) {
				t.Fatalf("LandOntoBranch = %v, want no merge-tree message %q in the path list", err, word)
			}
		}
		if got := git(t, r, "rev-parse", "feature/x"); got != tipX {
			t.Fatalf("branch moved to %s, want %s", got, tipX)
		}
	})
	t.Run("bad commit id", func(t *testing.T) {
		r, _, _, _ := ontoFixture(t)
		for _, rev := range []string{"", "deadbeef", "feature/x"} {
			if _, err := LandOntoBranch(r, "feature/x", rev, "m"); err == nil {
				t.Errorf("LandOntoBranch(%q) = nil, want a refusal", rev)
			}
		}
	})
}
