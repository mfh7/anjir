package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Worktrees returns the worktree paths git prints for dir's repository, main
// worktree first, with symlinks left as git prints them. A worktree entry
// another git process is still creating is waited out through worktreeBusyCtx;
// after the last wait the error matches ErrWorktreeBusy and keeps git's own
// message. ctx bounds the git calls and the waits together.
func Worktrees(ctx context.Context, dir string) ([]string, error) {
	runGit := func(repo string, args ...string) (string, error) {
		return runWorktreesGit(ctx, repo, args...)
	}
	out, err := worktreeBusyCtx(ctx, dir, runGit, nil, "worktree", "list", "--porcelain")
	if err != nil {
		if worktreeBusyError(err) {
			return nil, fmt.Errorf("%w: %w", ErrWorktreeBusy, err)
		}
		return nil, err
	}
	var paths []string
	for line := range strings.SplitSeq(out, "\n") {
		if path, ok := strings.CutPrefix(line, "worktree "); ok {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

// runWorktreesGit runs one git command in dir under ctx and returns its
// stdout. A failure carries git's stderr, and a context that ended during the
// call returns an error matching ctx.Err().
func runWorktreesGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), ctxErr)
		}
		if !errors.Is(err, exec.ErrWaitDelay) {
			return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
		}
	}
	return stdout.String(), nil
}
