package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/mfh7/anjir/v2/internal/app"
)

// The event command registers itself, so its line in the command table stays
// out of commands.go.
func init() {
	commands["event"] = cmdEvent
}

// usageEvent is the one line a bad event command line returns.
const usageEvent = "usage: anjir2 event manager-turn|session-start"

// eventApp is the operations the event command needs from the App.
type eventApp interface {
	ForwardManagerTurn(ctx context.Context, repo string, stdin io.Reader) error
	SessionStartContext(ctx context.Context, repo string, stdin io.Reader, stdout io.Writer) error
}

// eventAppFor builds the App the event command runs on. A test replaces it, so
// the command can be driven without a herdr.
var eventAppFor = func() eventApp { return app.New(app.Opts{}) }

// cmdEvent runs `anjir2 event manager-turn|session-start`. Both are Claude Code
// hooks: the hook JSON is on stdin, and each subcommand exits 0 in every case,
// so a hook never disturbs the session. Only a bad command line is a normal
// usage error.
func cmdEvent(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New(usageEvent)
	}
	switch args[0] {
	case "manager-turn":
		return eventManagerTurn(ctx)
	case "session-start":
		return eventSessionStart(ctx)
	}
	return errors.New(usageEvent)
}

// eventManagerTurn forwards one finished manager turn to the architect pane. It
// is a Claude Code Stop hook run by the manager's profile, and the turn belongs
// to the manager only when this process runs in the manager pane.
//
// A Stop hook with exit code 2 blocks the stop, so manager-turn exits 0 in
// every case, including a send error: the error goes to stderr and nothing
// else.
func eventManagerTurn(ctx context.Context) error {
	repo, err := repoRoot()
	if err != nil {
		// Not inside a repository: the hook runs in the session's directory,
		// so there is nothing to forward to and nothing to report.
		return nil
	}
	if err := eventAppFor().ForwardManagerTurn(ctx, repo, os.Stdin); err != nil {
		fmt.Fprintf(os.Stderr, "anjir2: event manager-turn: %v\n", err)
	}
	return nil
}

// eventSessionStart prints the context a seat gets back after a start, a
// /clear, a compact or a resume. It is a Claude Code SessionStart hook: the
// context is printed to stdout only in a seat pane, and every error goes to
// stderr while the hook still exits 0, so a failing hook never disturbs the
// session.
func eventSessionStart(ctx context.Context) error {
	repo, err := repoRoot()
	if err != nil {
		// Not inside a repository: no ledger and no seat, so nothing to print.
		return nil
	}
	if err := eventAppFor().SessionStartContext(ctx, repo, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "anjir2: event session-start: %v\n", err)
	}
	return nil
}
