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
	if _, err := run(repo, "worktree", "prune"); err != nil {
		return err
	}
	_, err := run(repo, "worktree", "add", "-B", branch, dir, rev)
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
// branch; an absent branch is not an error. Under test both paths are guarded.
func RemoveLandWorktree(repo, dir, branch string) error {
	if err := guardWrites(repo); err != nil {
		return err
	}
	if err := guardWrites(dir); err != nil {
		return err
	}
	if _, err := os.Stat(dir); err == nil {
		if _, err := run(repo, "worktree", "remove", "--force", dir); err != nil {
			return err
		}
	}
	if _, err := run(repo, "worktree", "prune"); err != nil {
		return err
	}
	exists, err := branchExists(repo, branch)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	_, err = run(repo, "branch", "-D", branch)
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
