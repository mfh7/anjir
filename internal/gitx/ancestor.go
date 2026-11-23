package gitx

import (
	"errors"
	"os/exec"
)

// CommitSHA resolves rev to the full sha of the commit it names and reports
// whether rev names one at all; ok is false when it does not, and cannot tell
// a bad rev from a missing object. Any other git failure is returned. It
// reads only, and never fetches.
func CommitSHA(repo, rev string) (string, bool, error) {
	sha, err := run(repo, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err == nil {
		return sha, true, nil
	}
	// rev-parse --verify --quiet exits 1 exactly when rev names no commit.
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", false, nil
	}
	return "", false, err
}

// IsAncestor reports whether commit is an ancestor of the local branch
// refs/heads/<branch>, branch itself included. A commit git cannot read and a
// branch that does not exist are errors, not a false answer. It reads only, and
// never fetches.
func IsAncestor(repo, commit, branch string) (bool, error) {
	_, err := run(repo, "merge-base", "--is-ancestor", commit, "refs/heads/"+branch)
	if err == nil {
		return true, nil
	}
	// merge-base --is-ancestor exits 1 exactly when commit is not an ancestor.
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return false, err
}
