package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

func init() {
	commands["wait"] = cmdWait
}

// usageWait is the line a bad wait command line returns.
const usageWait = `usage: anjir2 wait T-n "<what I do when it ends>" | wait --until HH:MM "<reason>" | wait --hold T-n|D-n "<step>" | wait --hold --until HH:MM "<step>"   record that the manager waits; --hold keeps running until the wait is over`

// waitTaskID is the shape of a task id.
var waitTaskID = regexp.MustCompile(`^T-[0-9]+$`)

// waitDecisionID is the shape of a decision id.
var waitDecisionID = regexp.MustCompile(`^D-[0-9]+$`)

// waitFunc is the record runWait calls; cmdWait passes the real app.Wait and a
// test passes a fake.
type waitFunc func(repo, task, text string) (string, error)

// waitUntilFunc is the wait-until record runWait calls; cmdWait passes the real
// app.WaitUntil and a test passes a fake.
type waitUntilFunc func(repo, hhmm, text string) (string, error)

// holdFunc runs one hold form: it records, calls confirm with the confirm line
// before the hold begins, holds, and returns the end line.
type holdFunc func(ctx context.Context, repo, kind, arg, text string, confirm func(string)) (string, error)

// cmdWait runs `anjir2 wait T-n "<text>"`, `anjir2 wait --until HH:MM "<text>"`
// or one of their --hold forms.
func cmdWait(ctx context.Context, args []string) error {
	a := app.New(app.Opts{})
	hold := func(ctx context.Context, repo, kind, arg, text string, confirm func(string)) (string, error) {
		switch kind {
		case "task":
			return a.WaitHoldTask(ctx, repo, arg, text, time.Now, waitSleepCtx, confirm)
		case "until":
			return a.WaitHoldUntil(ctx, repo, arg, text, time.Now, waitSleepCtx, confirm)
		case "decision":
			return a.WaitHoldDecision(ctx, repo, arg, text, time.Now, waitSleepCtx, confirm)
		}
		return "", fmt.Errorf("wait: unknown hold kind %q", kind)
	}
	return runWait(ctx, args, os.Stdout, repoRoot, a.Wait, a.WaitUntil, hold)
}

// waitSleepCtx waits for d or until ctx ends, whichever comes first. It
// returns ctx.Err() when ctx ends first.
func waitSleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// runWait checks the command line, records the wait and prints the one line
// that confirms it. For a hold form it calls hold, which prints the confirm
// line, and then prints the returned end line. The repository is found only
// after the command line is valid.
func runWait(ctx context.Context, args []string, stdout io.Writer, repo func() (string, error), record waitFunc, until waitUntilFunc, hold holdFunc) error {
	if len(args) > 0 && args[0] == "--hold" {
		kind, arg, text, ok := parseWaitHold(args[1:])
		if !ok {
			return errors.New(usageWait)
		}
		root, err := repo()
		if err != nil {
			return err
		}
		line, err := hold(ctx, root, kind, arg, text, func(s string) {
			fmt.Fprintln(stdout, s)
		})
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, line)
		return err
	}
	for _, a := range args {
		if a == "--hold" {
			return errors.New(usageWait)
		}
	}
	if len(args) > 0 && args[0] == "--until" {
		if len(args) < 3 {
			return errors.New(usageWait)
		}
		text := strings.Join(args[2:], " ")
		if strings.TrimSpace(text) == "" {
			return errors.New(usageWait)
		}
		root, err := repo()
		if err != nil {
			return err
		}
		line, err := until(root, args[1], text)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, line)
		return err
	}
	if len(args) > 0 && waitDecisionID.MatchString(args[0]) {
		return errors.New(`wait: D-n waits on an open decision and needs --hold; run anjir2 wait --hold D-n "<step>"`)
	}
	if len(args) < 2 || !waitTaskID.MatchString(args[0]) {
		return errors.New(usageWait)
	}
	text := strings.Join(args[1:], " ")
	if strings.TrimSpace(text) == "" {
		return errors.New(usageWait)
	}
	root, err := repo()
	if err != nil {
		return err
	}
	line, err := record(root, args[0], text)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, line)
	return err
}

// parseWaitHold parses the arguments after --hold: --until HH:MM, a task id or
// a decision id, then a nonblank text.
func parseWaitHold(args []string) (kind, arg, text string, ok bool) {
	if len(args) == 0 {
		return "", "", "", false
	}
	if args[0] == "--until" {
		if len(args) < 3 {
			return "", "", "", false
		}
		text = strings.Join(args[2:], " ")
		if strings.TrimSpace(text) == "" {
			return "", "", "", false
		}
		return "until", args[1], text, true
	}
	if len(args) >= 2 && waitDecisionID.MatchString(args[0]) {
		text = strings.Join(args[1:], " ")
		if strings.TrimSpace(text) == "" {
			return "", "", "", false
		}
		return "decision", args[0], text, true
	}
	if len(args) < 2 || !waitTaskID.MatchString(args[0]) {
		return "", "", "", false
	}
	text = strings.Join(args[1:], " ")
	if strings.TrimSpace(text) == "" {
		return "", "", "", false
	}
	return "task", args[0], text, true
}
