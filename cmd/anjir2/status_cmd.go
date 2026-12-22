package main

import (
	"context"
	"errors"
	"os"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

func init() {
	commands["status"] = cmdStatus
}

const usageStatus = "usage: anjir2 status [--seat manager|architect]"

// cmdStatus prints one seat's view of the repository: the block the SessionStart
// hook injects for that seat, then the seats, the occupancy and the questions
// waiting for the user. It only reads. With no --seat the seat is the one whose
// recorded pane equals HERDR_PANE_ID, falling back to the manager; an explicit
// --seat always wins. Two limits of the pane default: a pane that moved keeps
// its first id in HERDR_PANE_ID, and a repository served by a shared home may
// hold no pane of its own. Both fall back to the manager view, whose first line
// names its seat.
func cmdStatus(_ context.Context, args []string) error {
	seat, err := statusSeat(args)
	if err != nil {
		return err
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	a := app.New(app.Opts{})
	if seat == "" {
		if seat, err = a.StatusDefaultSeat(repo); err != nil {
			return err
		}
	}
	return a.Status(repo, seat, os.Stdout)
}

// statusSeat reads the arguments of status: none returns the empty seat, so the
// caller resolves the pane default, and exactly "--seat manager" or
// "--seat architect" names the seat. Anything else, a repeated flag or a stray
// argument, is refused with the usage line.
func statusSeat(args []string) (string, error) {
	switch {
	case len(args) == 0:
		return "", nil
	case len(args) == 2 && args[0] == "--seat" && (args[1] == "manager" || args[1] == "architect"):
		return args[1], nil
	}
	return "", errors.New(usageStatus)
}
