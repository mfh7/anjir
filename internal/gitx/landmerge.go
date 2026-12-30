package gitx

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// AddLandWorktree adds a worktree at dir on branch at rev; prune and -B clear
// a crashed land's leftover. Under test both paths must be inside the temp dir.
func AddLandWorktree(repo, dir, branch, rev string) error {
	if err := guardWrites(repo); err != nil {
		return err
	}
	if err := guardWrites(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return fmt.Errorf("create worktree parent: %w", err)
	}
	if _, err := worktreeBusy(repo, run, nil, "worktree", "prune"); err != nil {
		return err
	}
	_, err := worktreeBusy(repo, run, nil, "worktree", "add", "-B", branch, dir, rev)
	return err
}

// SquashInto merges rev into the index of dir without a commit and returns the
// staged tree; a real conflict is ErrMergeConflict and writes nothing.
func SquashInto(dir, rev string) (string, error) {
	if err := guardWrites(dir); err != nil {
		return "", err
	}
	if _, err := run(dir, "merge", "--squash", rev); err != nil {
		conflict := strings.TrimSpace(err.Error())
		_, _ = run(dir, "merge", "--abort")
		_, _ = run(dir, "reset", "--hard", "HEAD")
		if mergeConflict(err) {
			return "", fmt.Errorf("%w: squash merge conflict or failure (%s)", ErrMergeConflict, conflict)
		}
		return "", fmt.Errorf("squash merge failure (%s)", conflict)
	}
	return writeTree(dir)
}

// RemoveLandWorktree removes the worktree at dir when it exists, then the
// branch; an absent branch is not an error. A stat error other than not-exist
// stops before the prune and branch delete. Under test both paths are guarded.
func RemoveLandWorktree(repo, dir, branch string) error {
	if err := guardWrites(repo); err != nil {
		return err
	}
	if err := guardWrites(dir); err != nil {
		return err
	}
	switch _, err := os.Stat(dir); {
	case err == nil:
		if _, err := worktreeBusy(repo, run, nil, "worktree", "remove", "--force", dir); err != nil {
			return err
		}
	case errors.Is(err, os.ErrNotExist):
	default:
		return fmt.Errorf("stat worktree %s: %w", dir, err)
	}
	if _, err := worktreeBusy(repo, run, nil, "worktree", "prune"); err != nil {
		return err
	}
	exists, err := branchExists(repo, branch)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	_, err = worktreeBusy(repo, run, nil, "branch", "-D", branch)
	return err
}

// branchExists reports whether repo has a local branch named branch; a branch
// that cannot be looked up is an error, not an absent branch.
func branchExists(repo, branch string) (bool, error) {
	_, err := run(repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	if err == nil {
		return true, nil
	}
	// rev-parse --verify exits 1 exactly when the ref does not resolve.
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return false, err
}

// TreeOf returns the tree hash of the commit rev. It writes nothing.
func TreeOf(repo, rev string) (string, error) {
	return run(repo, "rev-parse", "--verify", rev+"^{tree}")
}

// ErrAlreadyMerged is returned when the merged sha is already an ancestor of
// the base, as a retry after the merge commit was landed leaves it.
var ErrAlreadyMerged = errors.New("already merged")

// LandMergeCommit records merged as merged into base with one merge commit: it
// builds a commit from tree with first and merged as parents, then moves base
// onto it with a fast-forward. The caller holds the land lock and passes the
// tree it has verified or tested on the current base.
//
// Refused, with one line each: a base that is not clean and checked out
// (landReady), a merged sha already an ancestor of base (a retry after the move,
// ErrAlreadyMerged), and a base head that is no longer first. A crash before
// the fast-forward leaves an unreferenced commit and no ref move.
func LandMergeCommit(repo, base, message, tree, first, merged string) (string, error) {
	if err := guardWrites(repo); err != nil {
		return "", err
	}
	if err := checkObjectID("land tree", tree); err != nil {
		return "", err
	}
	if err := checkObjectID("land first", first); err != nil {
		return "", err
	}
	if err := checkObjectID("land merged", merged); err != nil {
		return "", err
	}
	if err := landReady(repo, base); err != nil {
		return "", err
	}
	baseHead, err := runMerge(repo, "rev-parse", "--verify", base+"^{commit}")
	if err != nil {
		return "", err
	}
	// The ancestor check is the explicit stop of a second run of the same
	// upstream: the first run's merge commit made merged an ancestor of base.
	_, err = runMerge(repo, "merge-base", "--is-ancestor", merged, base)
	if err == nil {
		return "", fmt.Errorf("land: %s is already merged into %s: %w", merged, base, ErrAlreadyMerged)
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		return "", fmt.Errorf("land: check whether %s is already merged into %s: %w", merged, base, err)
	}
	if baseHead != first {
		return "", fmt.Errorf("land: base %q moved to %s, not the first parent %s", base, baseHead, first)
	}
	newCommit, err := runMergeInput(repo, message+"\n", "commit-tree", tree, "-p", first, "-p", merged)
	if err != nil {
		return "", fmt.Errorf("land: build the merge commit: %w", err)
	}
	if !objectID(newCommit) {
		return "", fmt.Errorf("land: commit-tree printed %q, not a commit id", newCommit)
	}
	for _, check := range []struct {
		name string
		rev  string
		want string
	}{
		{"first parent", newCommit + "^1", first},
		{"second parent", newCommit + "^2", merged},
		{"tree", newCommit + "^{tree}", tree},
	} {
		got, err := runMerge(repo, "rev-parse", check.rev)
		if err != nil {
			return "", fmt.Errorf("land: re-read the new commit's %s: %w", check.name, err)
		}
		if got != check.want {
			return "", fmt.Errorf("land: the new commit's %s is %s, want %s", check.name, got, check.want)
		}
	}
	landCheck(landBeforeCommit)
	if _, err := runMerge(repo, "merge", "--ff-only", newCommit); err != nil {
		return "", fmt.Errorf("land: move %q onto the merge commit: %w", base, err)
	}
	return newCommit, nil
}
