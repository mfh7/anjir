package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/deliver"
)

func init() {
	commands["say"] = cmdSay
}

// usageSay is the one line a bad say command line returns. It says what the
// command proves (acceptance by herdr, not that the agent has read the message)
// and that the success line names the target only, not the pane id.
const usageSay = "usage: anjir2 say --to manager|architect [--from NAME] TEXT...   send a message to the manager or the architect pane (one message, one turn; accepted, not proof of reading; success prints the target and how it went, not the pane id)"

// saySendFunc is the send runSay calls; cmdSay passes the real app.Say and a
// test passes a fake.
type saySendFunc func(ctx context.Context, repo, to, from, text string) (deliver.Result, error)

// cmdSay sends a message to the manager or the architect pane. The text is the
// remaining arguments joined with single spaces, or stdin when the one argument
// is "-".
func cmdSay(ctx context.Context, args []string) error {
	return runSay(ctx, args, os.Stdin, os.Stdout, app.New(app.Opts{}).Say)
}

// runSay parses the say command line, checks it, sends through say and prints
// the success line on stdout. Every usage error returns usageSay and sends
// nothing. The repository is found only after the command line is valid.
func runSay(ctx context.Context, args []string, stdin io.Reader, stdout io.Writer, say saySendFunc) error {
	fs := flag.NewFlagSet("say", flag.ContinueOnError)
	// The flag package's own diagnostics would escape the one-line contract.
	fs.SetOutput(io.Discard)
	to := fs.String("to", "", "target pane: manager or architect (required)")
	from := fs.String("from", "", "optional sender name (letters, digits, dash, underscore only, max 20 chars)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return errors.New(usageSay)
	}

	if *to != "manager" && *to != "architect" {
		return errors.New(usageSay)
	}
	if *from != "" {
		validFrom := regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
		if len(*from) > 20 || !validFrom.MatchString(*from) {
			return errors.New(usageSay)
		}
	}
	if len(pos) == 0 {
		return errors.New(usageSay)
	}

	var text string
	if len(pos) == 1 && pos[0] == "-" {
		text, err = app.SayFromStdin(stdin)
		if err != nil {
			return fmt.Errorf("%w; %s", err, usageSay)
		}
	} else {
		text = strings.Join(pos, " ")
	}
	if strings.TrimSpace(text) == "" {
		return errors.New(usageSay)
	}

	repo, err := repoRoot()
	if err != nil {
		return err
	}
	res, err := say(ctx, repo, *to, *from, text)
	if err != nil {
		return err
	}
	if res.Held {
		fmt.Fprintf(stdout, "queued: %s is being refreshed (/clear); delivered after its continue line\n", *to)
		return nil
	}
	// The pane id is not printed: it would need a second ledger read after the
	// send. The line names the target only.
	switch {
	case res.Native:
		fmt.Fprintf(stdout, "sent to %s (native)\n", *to)
		return nil
	case res.Typing:
		fmt.Fprintf(stdout, "queued: %s is typing; delivered when the input line is clear\n", *to)
	case res.QueueOnly:
		fmt.Fprintf(stdout, "queued: %s is a Pi pane that takes no typed line; the message is in inbox file %s and is delivered when its native route works\n", *to, res.Path)
	case res.Queued:
		fmt.Fprintf(stdout, "queued: %s is waiting for the user; delivered when the pane is free\n", *to)
	default:
		fmt.Fprintf(stdout, "sent to %s (inbox file %s)\n", *to, res.Path)
	}
	// Every path that did not go native names why, queued or not, so the
	// sender can tell a busy seat from a route that will not come back alone.
	if res.Why != "" {
		fmt.Fprintf(stdout, "why not native: %s\n", res.Why)
	}
	return nil
}
