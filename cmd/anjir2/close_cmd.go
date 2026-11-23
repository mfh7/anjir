package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

func init() {
	commands["close"] = cmdClose
}

const closeUsage = `usage: anjir2 close T-n [--cause brief|scope|design|writer|outside] "<reason>"  or  anjir2 close T-n --landed <sha> "<reason>"`

// cmdClose closes a task with a reason, optionally recording a stop cause, or
// marks a task done whose work was landed on the base branch by hand.
func cmdClose(_ context.Context, args []string) error {
	rev, hasLanded, args, err := landedArg(args)
	if err != nil {
		return err
	}
	cause, hasCause, rest, err := closeArgs(args)
	if err != nil {
		return err
	}
	if hasLanded && hasCause {
		return errors.New("--landed and --cause do not go together; " + closeUsage)
	}
	if len(rest) < 2 {
		return errors.New(closeUsage)
	}
	taskID := rest[0]
	reason := strings.Join(rest[1:], " ")
	if reason == "" && !hasCause {
		return errors.New("reason is empty")
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	a := app.New(app.Opts{})
	if hasLanded {
		sha, err := a.CloseLanded(repo, taskID, rev, reason)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stdout, "anjir2: %s is done, landed by hand as %s\n", taskID, sha)
		return nil
	}
	if hasCause {
		err = a.CloseWithCause(repo, taskID, cause, reason)
	} else {
		err = a.Close(repo, taskID, reason)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "anjir2: closed %s\n", taskID)
	return nil
}

// landedArg splits the arguments into the optional --landed value and the rest.
func landedArg(args []string) (string, bool, []string, error) {
	var rev string
	has := false
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] != "--landed" {
			rest = append(rest, args[i])
			continue
		}
		if i+1 >= len(args) {
			return "", false, nil, errors.New("--landed needs a value; " + closeUsage)
		}
		rev, has = args[i+1], true
		i++
	}
	return rev, has, rest, nil
}

// closeArgs splits the arguments into the optional --cause value and the rest.
func closeArgs(args []string) (string, bool, []string, error) {
	var cause string
	hasCause := false
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] != "--cause" {
			rest = append(rest, args[i])
			continue
		}
		if i+1 >= len(args) {
			return "", false, nil, errors.New("--cause needs a value; " + closeUsage)
		}
		cause, hasCause = args[i+1], true
		i++
	}
	return cause, hasCause, rest, nil
}
