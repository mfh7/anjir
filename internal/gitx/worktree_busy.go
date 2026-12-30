package gitx

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrWorktreeBusy marks a git failure caused by a worktree entry another
// process is still creating after every wait in worktreeBusyWaits.
var ErrWorktreeBusy = errors.New("worktree entry is still being created")

// worktreeBusyWaits are the waits between retries when another git process is
// halfway through creating a worktree entry. A package variable so tests run
// fast.
var worktreeBusyWaits = []time.Duration{
	50 * time.Millisecond,
	100 * time.Millisecond,
	200 * time.Millisecond,
	400 * time.Millisecond,
	800 * time.Millisecond,
}

// worktreeBusyHook runs after each wait; nil outside the tests, like landHook.
var worktreeBusyHook func()

// gitRunner runs one git command in repo with args.
type gitRunner func(repo string, args ...string) (string, error)

// worktreeNext picks the arguments of the next try after a failed one. A false
// retry returns the failed try's error; a non-nil err returns that error.
type worktreeNext func(failed error) (args []string, retry bool, err error)

// worktreeBusy runs one git command through runGit and repeats it after each
// wait in worktreeBusyWaits while the error names a worktree entry another
// process is still creating: a path holding both "worktrees/" and
// "/commondir". The words around the path differ by system and language, so
// only the path parts are matched. Any other error returns at once; after the
// last wait git's own error returns unchanged. next, when not nil, runs after
// each wait and may change the next try's arguments or stop the retries.
func worktreeBusy(repo string, runGit gitRunner, next worktreeNext, args ...string) (string, error) {
	return worktreeBusyCtx(context.Background(), repo, runGit, next, args...)
}

// worktreeBusyCtx is worktreeBusy bounded by ctx: ctx bounds the git calls and
// the waits together. When ctx ends, during a call or a wait, it returns at
// once with an error matching ctx.Err() and starts no further git call.
func worktreeBusyCtx(ctx context.Context, repo string, runGit gitRunner, next worktreeNext, args ...string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", ctxFailure(args, err)
	}
	out, err := runGit(repo, args...)
	for attempt := 0; worktreeBusyError(err) && attempt < len(worktreeBusyWaits); attempt++ {
		if err := waitWorktreeBusy(ctx, worktreeBusyWaits[attempt]); err != nil {
			return out, ctxFailure(args, err)
		}
		if worktreeBusyHook != nil {
			worktreeBusyHook()
		}
		if next != nil {
			nextArgs, retry, nerr := next(err)
			if nerr != nil {
				return out, nerr
			}
			if !retry {
				return out, err
			}
			if nextArgs != nil {
				args = nextArgs
			}
		}
		if err := ctx.Err(); err != nil {
			return out, ctxFailure(args, err)
		}
		out, err = runGit(repo, args...)
	}
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil && !errors.Is(err, ctxErr) {
			return out, ctxFailure(args, ctxErr)
		}
	}
	return out, err
}

// waitWorktreeBusy waits d, or returns ctx.Err() when ctx ends first.
func waitWorktreeBusy(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// ctxFailure labels a git command's context failure with its arguments.
func ctxFailure(args []string, err error) error {
	if len(args) == 0 {
		return err
	}
	return fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
}

// worktreeBusyError reports whether err names a worktree entry holding both
// "worktrees/" and "/commondir": git's failure to read an entry another git
// process is still creating.
func worktreeBusyError(err error) bool {
	if err == nil {
		return false
	}
	text := err.Error()
	i := strings.Index(text, "worktrees/")
	if i < 0 {
		return false
	}
	return strings.Contains(text[i+len("worktrees/"):], "/commondir")
}
