package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// The event command registers itself, so its line in the command table stays
// out of commands.go.
func init() {
	commands["event"] = cmdEvent
}

// usageEvent is the one line a bad event command line returns.
const usageEvent = "usage: anjir2 event manager-turn|session-start|pre-tool-use|user-prompt"

// eventApp is the operations the event command needs from the App.
type eventApp interface {
	ForwardManagerTurn(ctx context.Context, repo string, stdin io.Reader) error
	SessionStartContext(ctx context.Context, repo string, stdin io.Reader, stdout io.Writer) error
	PreToolUseDecision(ctx context.Context, repo string, stdin io.Reader, stdout io.Writer) error
	UserPromptContext(ctx context.Context, repo string, stdin io.Reader, stdout io.Writer) error
}

// eventAppFor builds the App the event command runs on. A test replaces it, so
// the command can be driven without a herdr.
var eventAppFor = func() eventApp { return app.New(app.Opts{}) }

// cmdEvent runs `anjir2 event manager-turn|session-start|pre-tool-use|user-prompt`.
// All four are Claude Code hooks: the hook JSON is on stdin, and each subcommand
// exits 0 in every case, so a hook never disturbs the session. Only a bad
// command line is a normal usage error.
func cmdEvent(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New(usageEvent)
	}
	switch args[0] {
	case "manager-turn":
		return eventManagerTurn(ctx)
	case "session-start":
		return eventSessionStart(ctx)
	case "pre-tool-use":
		return eventPreToolUse(ctx)
	case "user-prompt":
		return eventUserPrompt(ctx)
	}
	return errors.New(usageEvent)
}

// hookOutsidePane reports whether the command line is a per-call hook (event
// pre-tool-use or event user-prompt) run outside a herdr pane. Every seat runs
// in a herdr pane, so such a session is no seat and the hook prints nothing;
// it returns before checkLayout and repoRoot, which each run git worktree
// list, a cost on every tool call and every message in a repository with many
// worktrees.
func hookOutsidePane(name string, rest []string) bool {
	if name != "event" || len(rest) != 1 {
		return false
	}
	if rest[0] != "pre-tool-use" && rest[0] != "user-prompt" {
		return false
	}
	return os.Getenv("HERDR_PANE_ID") == ""
}

// eventManagerTurn is the old Claude Code Stop hook command. It forwards
// nothing now (the architect gets questions and one summary per ticket), but it
// still exists and exits 0 in every case, so a Stop hook installed earlier does
// not fail or block a stop; an exit code 2 would. An error of the App goes to
// stderr and nothing else.
func eventManagerTurn(ctx context.Context) error {
	repo, err := repoRoot()
	if err != nil {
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

// eventPreToolUse is the Claude Code PreToolUse hook of the manager's menu: the
// decision of the App goes to stdout, and every error goes to stderr while the
// hook still exits 0. Only the App's own deny stops a tool call; any other
// outcome, an error included, lets the call through.
func eventPreToolUse(ctx context.Context) error {
	repo, err := repoRoot()
	if err != nil {
		// Not inside a repository: no ledger and no seat, so nothing to decide.
		return nil
	}
	if err := eventAppFor().PreToolUseDecision(ctx, repo, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "anjir2: event pre-tool-use: %v\n", err)
	}
	return nil
}

// eventUserPrompt is the Claude Code UserPromptSubmit hook: the line the App writes
// goes to stdout, where Claude Code adds it to the context of the turn, and every
// error goes to stderr while the hook still exits 0, so a failing hook never
// blocks a prompt.
func eventUserPrompt(ctx context.Context) error {
	repo, err := repoRoot()
	if err != nil {
		// Not inside a repository: no ledger and no seat, so no line to print.
		return nil
	}
	if err := eventAppFor().UserPromptContext(ctx, repo, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "anjir2: event user-prompt: %v\n", err)
	}
	return nil
}
