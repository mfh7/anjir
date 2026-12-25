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

// usageGoalShow is the line a bad `goal show` command line returns.
const usageGoalShow = "usage: anjir2 goal show"

// usageGoalCheck is the line a bad `goal check` command line returns.
const usageGoalCheck = "usage: anjir2 goal check"

// usageGoalDone is the line a bad `goal done` command line returns.
const usageGoalDone = "usage: anjir2 goal done --decision D-n"

// usageGoalClear is the line a bad `goal clear` command line returns.
const usageGoalClear = "usage: anjir2 goal clear --decision D-n"

// usageGoal is the text for a missing or unknown goal subcommand.
const usageGoal = usageGoalSet + "\n" + usageGoalShow + "\n" + usageGoalCheck + "\n" + usageGoalDone + "\n" + usageGoalClear

// goalDeps is what the goal command calls. cmdGoal passes the real repository
// and app functions; a test passes fakes.
type goalDeps struct {
	repo       func() (string, error)
	set        func(repo, target, decision, evidence, accept string) (string, error)
	show       func(repo string) (string, error)
	check      func(repo string) (string, error)
	checkAfter func(repo, task string) (string, error)
	end        func(repo, verb, decision string) (string, error)
}

// cmdGoal runs `anjir2 goal set`, `goal show`, `goal check`, `goal done` and
// `goal clear`.
func cmdGoal(ctx context.Context, args []string) error {
	return runGoal(args, os.Stdout, realGoalDeps(ctx))
}

// realGoalDeps is the wiring cmdGoal uses. It uses repoRoot, not pushRepo, so
// a linked worktree sets, shows and checks the goal in the main worktree's
// ledger. ctx cancels a running check's evidence command.
func realGoalDeps(ctx context.Context) goalDeps {
	a := app.New(app.Opts{})
	return goalDeps{
		repo:       repoRoot,
		set:        a.GoalSet,
		show:       a.GoalShow,
		check:      func(repo string) (string, error) { return a.GoalCheck(ctx, repo) },
		checkAfter: func(repo, task string) (string, error) { return a.GoalCheckAfter(ctx, repo, task) },
		end:        a.GoalEnd,
	}
}

// runGoal dispatches on the goal subcommand.
func runGoal(args []string, stdout io.Writer, d goalDeps) error {
	if len(args) == 0 {
		return errors.New(usageGoal)
	}
	switch args[0] {
	case "set":
		return runGoalSet(args[1:], stdout, d)
	case "show":
		return runGoalShow(args[1:], stdout, d)
	case "check":
		return runGoalCheck(args[1:], stdout, d)
	case "done":
		return runGoalEnd(args[1:], stdout, d, "done", usageGoalDone)
	case "clear":
		return runGoalEnd(args[1:], stdout, d, "clear", usageGoalClear)
	}
	return errors.New(usageGoal)
}

// runGoalEnd ends the active goal from the command line. It takes no
// positional argument and requires a non-blank --decision.
func runGoalEnd(args []string, stdout io.Writer, d goalDeps, verb, usage string) error {
	fs := flag.NewFlagSet("goal "+verb, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	decision := fs.String("decision", "", "the user's decision D-n that ends the goal (required)")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 0 || strings.TrimSpace(*decision) == "" {
		return errors.New(usage)
	}
	repo, err := d.repo()
	if err != nil {
		return err
	}
	line, err := d.end(repo, verb, *decision)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, line)
	return nil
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

// runGoalCheck runs the active goal's evidence command once from the command
// line and prints the result line.
func runGoalCheck(args []string, stdout io.Writer, d goalDeps) error {
	fs := flag.NewFlagSet("goal check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	// --after is hidden: no usage text names it, so only the detached child
	// that starts after a landing uses it.
	after := fs.String("after", "", "check after the landing of this task")
	pos, err := parseArgs(fs, args)
	if err != nil || len(pos) != 0 {
		return errors.New(usageGoalCheck)
	}
	hasAfter := setFlag(fs, "after")
	if hasAfter && !validTaskID(*after) {
		return errors.New(usageGoalCheck)
	}
	repo, err := d.repo()
	if err != nil {
		return err
	}
	var text string
	if hasAfter {
		text, err = d.checkAfter(repo, *after)
	} else {
		text, err = d.check(repo)
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, strings.TrimRight(text, "\n"))
	return nil
}

// runGoalShow prints the active goal from the command line.
func runGoalShow(args []string, stdout io.Writer, d goalDeps) error {
	if len(args) != 0 {
		return errors.New(usageGoalShow)
	}
	repo, err := d.repo()
	if err != nil {
		return err
	}
	text, err := d.show(repo)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, strings.TrimRight(text, "\n"))
	return nil
}
