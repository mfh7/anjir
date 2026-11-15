package gitx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// AddDetachedWorktree adds a detached worktree at dir for rev. Under test both
// the repository and the new directory must be inside the temp directory.
func AddDetachedWorktree(repo, dir, rev string) error {
	if err := guardWrites(repo); err != nil {
		return err
	}
	if err := guardWrites(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return fmt.Errorf("create worktree parent: %w", err)
	}
	_, err := run(repo, "worktree", "add", "--detach", dir, rev)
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

// RemoveDetachedWorktree removes the worktree at dir. Under test both paths
// must be inside the temp directory.
func RemoveDetachedWorktree(repo, dir string) error {
	if err := guardWrites(repo); err != nil {
		return err
	}
	if err := guardWrites(dir); err != nil {
		return err
	}
	_, err := run(repo, "worktree", "remove", "--force", dir)
	return err
}

// TreeOf returns the tree hash of the commit rev. It writes nothing.
func TreeOf(repo, rev string) (string, error) {
	return run(repo, "rev-parse", "--verify", rev+"^{tree}")
}
