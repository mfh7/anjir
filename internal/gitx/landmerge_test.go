package gitx

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot start a shell script by name")
	}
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

// landMergeFixture builds a repo whose main is at base, an upstream branch one
// commit ahead, and a ticket worktree holding the clean merge of the two. It
// returns the repo, the base and merged shas, the merge's tree and a message.
func landMergeFixture(t *testing.T) (r, base, merged, tree, message string) {
	t.Helper()
	r = repo(t)
	base = git(t, r, "rev-parse", "HEAD")
	git(t, r, "checkout", "-b", "upstream")
	writeFile(t, r, "upstream.txt", "upstream\n")
	git(t, r, "add", "upstream.txt")
	git(t, r, "commit", "-m", "upstream work")
	merged = git(t, r, "rev-parse", "HEAD")
	git(t, r, "checkout", "main")

	wt := filepath.Join(t.TempDir(), "ticket")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}
	writeFile(t, wt, "ticket.txt", "ticket\n")
	git(t, wt, "add", "ticket.txt")
	git(t, wt, "commit", "-m", "ticket work")
	git(t, wt, "merge", "--no-ff", merged, "-m", "merge upstream")
	tree = git(t, wt, "rev-parse", "HEAD^{tree}")
	message = "T-1087: merge upstream"
	return r, base, merged, tree, message
}

// TestLandMergeCommitTwoParentsAndMessage: the land builds one commit with the
// base head and the merged sha as parents, the given tree and the message, and
// moves the checkout onto it while the task worktree still exists.
func TestLandMergeCommitTwoParentsAndMessage(t *testing.T) {
	r, base, merged, tree, message := landMergeFixture(t)
	newCommit, err := LandMergeCommit(r, "main", message, tree, base, merged)
	if err != nil {
		t.Fatalf("LandMergeCommit: %v", err)
	}
	if got, want := git(t, r, "log", "-1", "--pretty=%P", newCommit), base+" "+merged; got != want {
		t.Fatalf("the merge commit's parents = %q, want %q", got, want)
	}
	if got := git(t, r, "log", "-1", "--pretty=%s", newCommit); got != message {
		t.Fatalf("the merge commit's subject = %q, want %q", got, message)
	}
	if got := git(t, r, "rev-parse", newCommit+"^{tree}"); got != tree {
		t.Fatalf("the merge commit's tree = %s, want %s", got, tree)
	}
	if got := git(t, r, "rev-parse", "main"); got != newCommit {
		t.Fatalf("main = %s, want the merge commit %s", got, newCommit)
	}
	for name, want := range map[string]string{"upstream.txt": "upstream\n", "ticket.txt": "ticket\n"} {
		data, err := os.ReadFile(filepath.Join(r, name))
		if err != nil {
			t.Fatalf("read %s after the land: %v", name, err)
		}
		if string(data) != want {
			t.Fatalf("%s after the land = %q, want %q", name, data, want)
		}
	}
}

// TestLandMergeCommitRefusedAlreadyMerged: a second land of the same upstream
// is the one-line refusal, and a sha that names no object is an error from the
// ancestor check, not a refusal and not a pass.
func TestLandMergeCommitRefusedAlreadyMerged(t *testing.T) {
	t.Run("second run", func(t *testing.T) {
		r, base, merged, tree, message := landMergeFixture(t)
		newCommit, err := LandMergeCommit(r, "main", message, tree, base, merged)
		if err != nil {
			t.Fatalf("the first LandMergeCommit: %v", err)
		}
		head := git(t, r, "rev-parse", "main")
		if head != newCommit {
			t.Fatalf("main = %s, want %s", head, newCommit)
		}
		_, err = LandMergeCommit(r, "main", message, tree, base, merged)
		if err == nil || !errors.Is(err, ErrAlreadyMerged) {
			t.Fatalf("the second LandMergeCommit = %v, want ErrAlreadyMerged", err)
		}
		if want := fmt.Sprintf("land: %s is already merged into %s: already merged", merged, "main"); err.Error() != want {
			t.Fatalf("the refusal = %q, want %q", err, want)
		}
		if got := git(t, r, "rev-parse", "main"); got != head {
			t.Fatalf("main moved to %s despite the refusal, want %s", got, head)
		}
	})

	t.Run("unknown object", func(t *testing.T) {
		r, base, _, tree, message := landMergeFixture(t)
		before := git(t, r, "rev-parse", "main")
		missing := strings.Repeat("e", 40)
		_, err := LandMergeCommit(r, "main", message, tree, base, missing)
		if err == nil || errors.Is(err, ErrAlreadyMerged) {
			t.Fatalf("LandMergeCommit with an unknown sha = %v, want a git error", err)
		}
		if !strings.Contains(err.Error(), "merge-base --is-ancestor") {
			t.Fatalf("the error = %v, want the failing ancestor check", err)
		}
		if got := git(t, r, "rev-parse", "main"); got != before {
			t.Fatalf("main moved to %s, want %s", got, before)
		}
	})
}

// TestLandMergeCommitRefusedMovedBase: a first parent that is no longer the
// base head is a refusal that builds no commit and moves no ref.
func TestLandMergeCommitRefusedMovedBase(t *testing.T) {
	r, base, merged, tree, message := landMergeFixture(t)
	writeFile(t, r, "moved.txt", "moved\n")
	git(t, r, "add", "moved.txt")
	git(t, r, "commit", "-m", "the base moved on")
	moved := git(t, r, "rev-parse", "main")

	_, err := LandMergeCommit(r, "main", message, tree, base, merged)
	want := fmt.Sprintf("land: base %q moved to %s, not the first parent %s", "main", moved, base)
	if err == nil || errors.Is(err, ErrAlreadyMerged) || err.Error() != want {
		t.Fatalf("LandMergeCommit on a moved base = %v, want %q", err, want)
	}
	if got := git(t, r, "rev-parse", "main"); got != moved {
		t.Fatalf("main moved to %s, want it left at %s", got, moved)
	}
}

// TestLandMergeCommitChecksTreeAndParents: the re-read checks see a tree that is
// not the new commit's tree, through a git that lies about one rev-parse call.
func TestLandMergeCommitChecksTreeAndParents(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot start a shell script by name")
	}
	r, base, merged, tree, message := landMergeFixture(t)
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("find the real git: %v", err)
	}
	bin := t.TempDir()
	script := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = rev-parse ]; then\ncase \"$2\" in\n*\"^{tree}\") echo %q; exit 0;;\nesac\nfi\nexec %q \"$@\"\n", strings.Repeat("1", 40), realGit)
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	_, err = LandMergeCommit(r, "main", message, tree, base, merged)
	want := fmt.Sprintf("land: the new commit's tree is %s, want %s", strings.Repeat("1", 40), tree)
	if err == nil || err.Error() != want {
		t.Fatalf("LandMergeCommit with a lying tree read = %v, want %q", err, want)
	}
	if got := git(t, r, "rev-parse", "main"); got != base {
		t.Fatalf("main moved to %s, want it left at %s", got, base)
	}
}

// TestLandMergeCommitEntryChecks: every sha argument is refused at entry unless
// it is a full hex object id, so an option-shaped string never reaches git.
func TestLandMergeCommitEntryChecks(t *testing.T) {
	r, base, merged, tree, message := landMergeFixture(t)
	for _, call := range []struct {
		name        string
		tree, first string
		merged      string
		want        string
	}{
		{"tree", "--help", base, merged, `land tree: "--help" is not a full hex object id`},
		{"first", tree, "main", merged, `land first: "main" is not a full hex object id`},
		{"merged", tree, base, "", `land merged: "" is not a full hex object id`},
	} {
		_, err := LandMergeCommit(r, "main", message, call.tree, call.first, call.merged)
		if err == nil || err.Error() != call.want {
			t.Fatalf("LandMergeCommit with a bad %s = %v, want %q", call.name, err, call.want)
		}
	}
	if got := git(t, r, "rev-parse", "main"); got != base {
		t.Fatalf("main moved to %s despite the entry refusals, want %s", got, base)
	}
}
