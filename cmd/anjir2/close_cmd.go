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

const closeUsage = `usage: anjir2 close T-n [--cause brief|scope|design|writer|outside] "<reason>"`

// cmdClose closes a task with a reason, optionally recording a stop cause.
func cmdClose(_ context.Context, args []string) error {
	cause, hasCause, rest, err := closeArgs(args)
	if err != nil {
		return err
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
