package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// usageGoalSet is the line a bad `goal set` command line returns.
const usageGoalSet = `usage: anjir2 goal set "<target>" --decision D-n [--evidence "<command>" --accept "<op> <number> [unit]"]`

// usageGoal is the line for a missing or unknown goal subcommand.
const usageGoal = usageGoalSet

// goalDeps is what the goal command calls. cmdGoal passes the real repository
// and app functions; a test passes fakes.
type goalDeps struct {
	repo func() (string, error)
	set  func(repo, target, decision, evidence, accept string) (string, error)
}

// cmdGoal runs `anjir2 goal set`.
func cmdGoal(_ context.Context, args []string) error {
	return runGoal(args, os.Stdout, realGoalDeps())
}

// realGoalDeps is the wiring cmdGoal uses. It uses repoRoot, not pushRepo, so
// a linked worktree sets the goal in the main worktree's ledger.
func realGoalDeps() goalDeps {
	a := app.New(app.Opts{})
	return goalDeps{repo: repoRoot, set: a.GoalSet}
}

// runGoal dispatches on the goal subcommand.
func runGoal(args []string, stdout io.Writer, d goalDeps) error {
	if len(args) == 0 || args[0] != "set" {
		return errors.New(usageGoal)
	}
	return runGoalSet(args[1:], stdout, d)
}

// runGoalSet stores the active goal from the command line.
func runGoalSet(args []string, stdout io.Writer, d goalDeps) error {
	fs := flag.NewFlagSet("goal set", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	decision := fs.String("decision", "", "the user's decision D-n that backs the goal (required)")
	evidence := fs.String("evidence", "", "the command that shows the goal is met")
	accept := fs.String("accept", "", "the acceptance expressed on that evidence")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 1 || strings.TrimSpace(*decision) == "" {
		return errors.New(usageGoalSet)
	}
	repo, err := d.repo()
	if err != nil {
		return err
	}
	line, err := d.set(repo, pos[0], *decision, *evidence, *accept)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, line)
	return nil
}
