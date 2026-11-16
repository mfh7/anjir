package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

func init() {
	commands["wait"] = cmdWait
}

// usageWait is the line a bad wait command line returns.
const usageWait = `usage: anjir2 wait T-n "<what I do when it ends>" | wait --until HH:MM "<reason>"   record that the manager waits`

// waitTaskID is the shape of a task id.
var waitTaskID = regexp.MustCompile(`^T-[0-9]+$`)

// waitFunc is the record runWait calls; cmdWait passes the real app.Wait and a
// test passes a fake.
type waitFunc func(repo, task, text string) (string, error)

// waitUntilFunc is the wait-until record runWait calls; cmdWait passes the real
// app.WaitUntil and a test passes a fake.
type waitUntilFunc func(repo, hhmm, text string) (string, error)

// cmdWait runs `anjir2 wait T-n "<text>"` or `anjir2 wait --until HH:MM "<text>"`.
func cmdWait(_ context.Context, args []string) error {
	a := app.New(app.Opts{})
	return runWait(args, os.Stdout, repoRoot, a.Wait, a.WaitUntil)
}

// runWait checks the command line, records the wait and prints the one line
// that confirms it. The repository is found only after the command line is valid.
func runWait(args []string, stdout io.Writer, repo func() (string, error), record waitFunc, until waitUntilFunc) error {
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
