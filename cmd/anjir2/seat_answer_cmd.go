package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// parseSeatAnswer reads the flags of `seat answer T-n`.
func parseSeatAnswer(args []string) (app.SeatAnswerRequest, error) {
	fs := flag.NewFlagSet("seat answer", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	allowOnce := fs.Bool("allow-once", false, "press Yes once when the command passes the repository's permission list")
	deny := fs.Bool("deny", false, "press No")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return app.SeatAnswerRequest{}, err
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		return app.SeatAnswerRequest{}, errors.New(seatUsage)
	}
	if *allowOnce == *deny {
		return app.SeatAnswerRequest{}, fmt.Errorf("seat answer needs exactly one of --allow-once and --deny; %s", seatUsage)
	}
	return app.SeatAnswerRequest{Task: strings.TrimSpace(pos[0]), Allow: *allowOnce}, nil
}

// cmdSeatAnswer answers the permission prompt of the task's one running claude
// seat.
func cmdSeatAnswer(ctx context.Context, args []string) error {
	req, err := parseSeatAnswer(args)
	if err != nil {
		return err
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	command, err := app.New(app.Opts{}).SeatAnswer(ctx, repo, req)
	if err != nil {
		return err
	}
	if req.Allow {
		fmt.Fprintf(os.Stdout, "anjir2: allowed once on %s: %s\n", req.Task, command)
		return nil
	}
	fmt.Fprintf(os.Stdout, "anjir2: denied on %s: %s; the agent now waits: tell it what to do instead\n", req.Task, command)
	return nil
}
