package gitx

import (
	"errors"
	"fmt"
	"strings"
)

// ErrBranchExists is returned by CreateBranch when the repository already has
// a local branch with the requested name.
var ErrBranchExists = errors.New("branch already exists")

// BranchExists reports whether repo has a local branch named branch; a branch
// that cannot be looked up is an error, not an absent branch.
func BranchExists(repo, branch string) (bool, error) {
	return branchExists(repo, branch)
}

// ValidBranchName is nil when git accepts branch as a local branch name; it
// writes nothing. The checks follow git branch itself: empty, a leading "-",
// HEAD, and a shorthand git would expand to another name are refused.
func ValidBranchName(repo, branch string) error {
	invalid := fmt.Errorf("git branch: %q is not a valid branch name", branch)
	if branch == "" || strings.HasPrefix(branch, "-") || branch == "HEAD" {
		return invalid
	}
	out, err := run(repo, "check-ref-format", "--branch", branch)
	if err != nil || out != branch {
		return invalid
	}
	return nil
}

// CreateBranch points a new local branch named branch at commit, an existing
// branch or a bad name is refused and no ref moves. Under test the repository
// must be inside the temp directory.
func CreateBranch(repo, branch, commit string) error {
	if err := guardWrites(repo); err != nil {
		return err
	}
	if err := ValidBranchName(repo, branch); err != nil {
		return err
	}
	exists, err := branchExists(repo, branch)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("git branch %s: %w", branch, ErrBranchExists)
	}
	if commit == "" {
		return errors.New("git branch: commit is empty")
	}
	_, err = run(repo, "branch", "--", branch, commit)
	return err
}
