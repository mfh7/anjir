package gitx

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Tracked reports whether git tracks p in repo: a tracked file, or a directory
// with at least one tracked file under it. An untracked, ignored or missing
// path is not tracked, so a worktree made from the branch does not hold it. p
// is repository-relative with forward slashes and is read literally: a "*" in
// the name is part of the name, not a pattern.
func Tracked(repo, p string) (bool, error) {
	cmd := exec.Command("git", "--literal-pathspecs", "ls-files", "-z", "--", p)
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		stderr := ""
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			stderr = strings.TrimSpace(string(exitErr.Stderr))
		}
		return false, fmt.Errorf("git ls-files %s: %w: %s", p, err, stderr)
	}
	return len(out) > 0, nil
}
