package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

func init() {
	commands["handoff"] = cmdHandoff
}

// handoffMaxBytes is the most bytes a handoff may hold (16 KiB).
const handoffMaxBytes = 16384

// usageHandoffWrite, usageHandoffShow and usageHandoff are the lines a bad
// handoff command line returns.
const (
	usageHandoffWrite = "usage: anjir2 handoff write --seat manager|architect   (the handoff on stdin, at most 16 KiB)"
	usageHandoffShow  = "usage: anjir2 handoff show --seat manager|architect"
	usageHandoff      = usageHandoffWrite + "\n" + usageHandoffShow
)

// handoffApp is what the handoff commands call. cmdHandoff passes the real app;
// a test passes a fake.
type handoffApp interface {
	HandoffWrite(repo, seat, text string) (int, error)
	HandoffWriteHome(ctx context.Context, repo, seat, text string) (string, string, error)
	HandoffShow(repo, seat string) (string, time.Time, bool, error)
}

// handoffDeps is the rest of what the handoff commands need: the repository
// and the app.
type handoffDeps struct {
	repo func() (string, error)
	app  handoffApp
}

// cmdHandoff runs `anjir2 handoff write|show`.
func cmdHandoff(ctx context.Context, args []string) error {
	return runHandoff(ctx, args, os.Stdin, os.Stdout, os.Stderr, handoffDeps{repo: repoRoot, app: app.New(app.Opts{})})
}

// runHandoff dispatches on the subcommand. The repository is found only after
// the command line is valid.
func runHandoff(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, d handoffDeps) error {
	if len(args) == 0 {
		return errors.New(usageHandoff)
	}
	switch args[0] {
	case "write":
		return runHandoffWrite(ctx, args[1:], stdin, stdout, stderr, d)
	case "show":
		return runHandoffShow(args[1:], stdout, d)
	}
	return errors.New(usageHandoff)
}

// parseHandoffSeat reads the --seat flag: it is required, takes no positional
// argument, and must be manager or architect.
func parseHandoffSeat(name string, args []string, usage string) (string, error) {
	fs := flag.NewFlagSet("handoff "+name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	seat := fs.String("seat", "", "whose handoff: manager or architect (required)")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 0 {
		return "", errors.New(usage)
	}
	if *seat != "manager" && *seat != "architect" {
		return "", errors.New(usage)
	}
	return *seat, nil
}

// runHandoffWrite stores the handoff read from stdin, at most 16 KiB. A longer
// input is an error, not a silent cut. After printing the stored line it stores
// the same handoff in the shared seat pane's repository when there is one,
// printing the home line on stdout or the note on stderr.
func runHandoffWrite(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, d handoffDeps) error {
	seat, err := parseHandoffSeat("write", args, usageHandoffWrite)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(stdin, handoffMaxBytes+1))
	if err != nil {
		return fmt.Errorf("read stdin: %w", err)
	}
	if len(data) > handoffMaxBytes {
		return errors.New("handoff exceeds 16 KiB")
	}
	repo, err := d.repo()
	if err != nil {
		return err
	}
	n, err := d.app.HandoffWrite(repo, seat, string(data))
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "handoff for %s stored (%d bytes)\n", seat, n)
	home, note, err := d.app.HandoffWriteHome(ctx, repo, seat, string(data))
	if err != nil {
		return err
	}
	if home != "" {
		fmt.Fprintf(stdout, "also stored in %s, the repository of the %s pane\n", home, seat)
	}
	if note != "" {
		fmt.Fprintf(stderr, "anjir2: %s\n", note)
	}
	return nil
}

// runHandoffShow prints the stored handoff exactly, with no line added. With
// nothing stored it fails.
func runHandoffShow(args []string, stdout io.Writer, d handoffDeps) error {
	seat, err := parseHandoffSeat("show", args, usageHandoffShow)
	if err != nil {
		return err
	}
	repo, err := d.repo()
	if err != nil {
		return err
	}
	text, _, ok, err := d.app.HandoffShow(repo, seat)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("no handoff stored for %s", seat)
	}
	fmt.Fprint(stdout, text)
	return nil
}
