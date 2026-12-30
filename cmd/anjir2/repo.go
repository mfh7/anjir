package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
)

// errNotWorktree marks a directory that is a copy of a worktree, not a worktree
// of the repository its .git points at.
var errNotWorktree = errors.New("not a worktree of the repository")

// notWorktreeError is the refusal for a copy of a worktree. Its text is the
// design's text; Is lets errors.Is find errNotWorktree.
type notWorktreeError struct {
	toplevel string
	main     string
}

func (e *notWorktreeError) Error() string {
	return fmt.Sprintf("this directory (%s) is not a worktree of the repository at %s, but a copy whose .git points there; anjir2 does not act on %s from a copy. To try anjir2 in a copy, run it in a fresh repository (git init) instead.", e.toplevel, e.main, e.main)
}

func (e *notWorktreeError) Is(target error) bool { return target == errNotWorktree }

// repoRoot returns the main working tree of the git repository that holds the
// current directory. A task's worktree lives outside the repository, and a
// worker runs `anjir2 report` from inside it; the main working tree is still
// the repository whose ledger and inbox the task belongs to.
func repoRoot() (string, error) {
	errNoRepo := errors.New("not in a git repository: run anjir2 inside one")
	paths, err := gitx.Worktrees(context.Background(), ".")
	if err != nil {
		if errors.Is(err, gitx.ErrWorktreeBusy) {
			return "", err
		}
		return "", errNoRepo
	}
	if len(paths) == 0 {
		return "", errNoRepo
	}
	top, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", errNoRepo
	}
	toplevel := strings.TrimSpace(string(top))
	main := paths[0]
	for _, path := range paths {
		if samePath(toplevel, path) {
			return main, nil
		}
	}
	return "", &notWorktreeError{toplevel: toplevel, main: main}
}

// samePath reports whether two paths name the same directory, resolving
// symlinks (macOS /var -> /private/var) and falling back to a clean path.
func samePath(a, b string) bool {
	ra, err := filepath.EvalSymlinks(a)
	if err != nil {
		ra = filepath.Clean(a)
	}
	rb, err := filepath.EvalSymlinks(b)
	if err != nil {
		rb = filepath.Clean(b)
	}
	return ra == rb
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
