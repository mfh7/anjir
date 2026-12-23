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

func init() {
	commands["seat"] = cmdSeat
}

const seatUsage = `usage: anjir2 seat open T-n --seat <name> --prompt-file <path> [--harness h] [--model m] [--effort e] [--decision D-n] [--no-watchdog]
       anjir2 seat answer T-n --allow-once | --deny`

// cmdSeat handles the seat subcommands: open and answer.
func cmdSeat(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(seatUsage)
	}
	if args[0] == "answer" {
		return cmdSeatAnswer(ctx, args[1:])
	}
	if args[0] != "open" {
		return errors.New(seatUsage)
	}
	req, err := parseSeatOpen(args[1:])
	if err != nil {
		return err
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	if err := app.New(app.Opts{NoWatchdog: req.NoWatchdog, BuiltinQuota: builtinQuota()}).SeatOpen(ctx, repo, req); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "anjir2: opened %s on %s\n", req.Seat, req.Task)
	return nil
}

// parseSeatOpen reads the flags of `seat open T-n`.
func parseSeatOpen(args []string) (app.SeatOpenRequest, error) {
	fs := flag.NewFlagSet("seat open", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	seat := fs.String("seat", "", "the reviewing seat to open (a seat with does = review)")
	promptFile := fs.String("prompt-file", "", "the file holding the seat's prompt (at most 64 KiB)")
	h := fs.String("harness", "", "harness override")
	m := fs.String("model", "", "model override")
	e := fs.String("effort", "", "effort override")
	decision := fs.String("decision", "", "decision (D-n) that names the harness, model and effort overrides")
	noWatchdog := fs.Bool("no-watchdog", false, "do not start the watchdog")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return app.SeatOpenRequest{}, err
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		return app.SeatOpenRequest{}, errors.New(seatUsage)
	}
	if strings.TrimSpace(*seat) == "" {
		return app.SeatOpenRequest{}, fmt.Errorf("seat open needs --seat; %s", seatUsage)
	}
	if strings.TrimSpace(*promptFile) == "" {
		return app.SeatOpenRequest{}, fmt.Errorf("seat open needs --prompt-file; %s", seatUsage)
	}
	return app.SeatOpenRequest{
		Task:       strings.TrimSpace(pos[0]),
		Seat:       strings.TrimSpace(*seat),
		PromptFile: *promptFile,
		Harness:    *h,
		Model:      *m,
		Effort:     *e,
		Decision:   *decision,
		NoWatchdog: *noWatchdog,
	}, nil
}
