package main

import (
	"errors"

	"github.com/mfh7/anjir/v2/internal/config"
	"os/exec"
	"strings"
)

// repoRoot returns the main working tree of the git repository that holds the
// current directory. A task's worktree lives outside the repository, and a
// worker runs `anjir2 report` from inside it; the main working tree is still
// the repository whose ledger and inbox the task belongs to.
func repoRoot() (string, error) {
	errNoRepo := errors.New("not in a git repository: run anjir2 inside one")
	out, err := exec.Command("git", "worktree", "list", "--porcelain").Output()
	if err != nil {
		return "", errNoRepo
	}
	for _, line := range strings.Split(string(out), "\n") {
		if path, ok := strings.CutPrefix(line, "worktree "); ok {
			return path, nil
		}
	}
	return "", errNoRepo
}

// checkLayout refuses the repository of the current directory when it still
// keeps its anjir2 state in the old folder. Outside a git repository there is
// nothing to check.
func checkLayout() error {
	repo, err := repoRoot()
	if err != nil {
		return nil
	}
	return config.CheckLayout(repo)
}
