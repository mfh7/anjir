package gitx

import (
	"strings"
	"time"
)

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
	out, err := runGit(repo, args...)
	for attempt := 0; worktreeBusyError(err) && attempt < len(worktreeBusyWaits); attempt++ {
		time.Sleep(worktreeBusyWaits[attempt])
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
		out, err = runGit(repo, args...)
	}
	return out, err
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
