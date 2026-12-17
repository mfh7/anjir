package app

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/mfh7/anjir/v2/internal/briefwrite"
)

// DetachBrief starts `anjir2 brief write` for req detached, without --detach,
// and waits until the child has registered a new task with its pid, as
// DetachRun does. The child starts in the caller's working folder (D-2481), so
// its relative paths name the files the caller named. It prints the log the
// child wrote so far, then the task id on stdout and one line on stderr, and
// returns without waiting for the child. A child that refuses or stops before
// it registers returns its exit code as a ChildExitError. There is no
// git-identity check: a brief-writing call commits nothing.
func (a *App) DetachBrief(ctx context.Context, repo string, req briefwrite.Request, stdout, stderr io.Writer) error {
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("detach: working folder: %w", err)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	known, err := taskIDs(l)
	if err != nil {
		return err
	}
	return a.detachStart(ctx, repo, cwd, "brief write", "writes", briefChildArgv(req), stdout, stderr,
		func(pid int) (string, bool, error) {
			return findRegisteredTask(l, known, pid)
		})
}

// briefChildArgv is the command line of the detached child: brief write with
// the request's flags in the equals form, so a value that starts with "--"
// stays a value, and without --detach.
func briefChildArgv(req briefwrite.Request) []string {
	argv := []string{"brief", "write"}
	if req.Mode == briefwrite.ModeFix {
		argv = append(argv, "--fix="+req.Fix, "--brief="+req.Brief)
	} else {
		argv = append(argv, "--from="+req.From)
	}
	return append(argv, "--out="+req.Out)
}
