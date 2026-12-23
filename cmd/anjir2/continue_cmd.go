package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
)

func init() {
	commands["continue"] = cmdContinue
}

// usageContinue is the one line a bad continue command line returns: one task
// id, an optional --dry-run or --detach, the reviewer lane change with its
// decision, and the user's own answers to a quota, a size and a fix question.
const usageContinue = "usage: anjir2 continue T-n [--dry-run] [--detach] [--reviewer-harness H] [--reviewer-model M] [--reviewer-effort E] [--decision D-n] [--quota-ok D-n] [--size-ok D-n] [--fix-ok D-n] [--findings <file>] [--to-branch <name>] [--onto-branch <name>]"

// continueApp builds the App cmdContinue runs on; a test replaces it so the
// command runs in process without a herdr.
var continueApp = func(opts app.Opts) appContinuer { return app.New(opts) }

// appContinuer is the one operation a continue needs from the App.
type appContinuer interface {
	Continue(ctx context.Context, repo, id string, dryRun bool, lane flow.Lane, w io.Writer) error
}

// continueDetach builds the App a detached continue uses. A test replaces it,
// so the command runs in process without starting a process.
var continueDetach = func(opts app.Opts) detachContinuer { return app.New(opts) }

// detachContinuer is the one operation a detached continue needs from the App.
type detachContinuer interface {
	DetachContinue(ctx context.Context, repo, id string, argv []string, stdout, stderr io.Writer) error
}

// continueFlags holds the continue command's flag values; newContinueFlagSet
// wires them.
// toBranchFlag records that the flag was set, so --to-branch= and
// --to-branch "" differ from the flag being absent.
type toBranchFlag struct {
	set bool
	val string
}

func (f *toBranchFlag) String() string { return f.val }
func (f *toBranchFlag) Set(v string) error {
	f.set = true
	f.val = v
	return nil
}

type continueFlags struct {
	dryRun, detach         *bool
	harness, model, effort *string
	decision               *string
	toBranch               *toBranchFlag
	ontoBranch             *toBranchFlag
	quotaOK                *string
	sizeOK                 *string
	fixOK                  *string
	findings               *string
}

// newContinueFlagSet defines the continue command's flags once, so a test
// parses a child command line exactly as cmdContinue parses the parent's.
func newContinueFlagSet() (*flag.FlagSet, *continueFlags) {
	fs := flag.NewFlagSet("continue", flag.ContinueOnError)
	f := &continueFlags{}
	f.dryRun = fs.Bool("dry-run", false, "print the plan and change nothing")
	f.detach = fs.Bool("detach", false, "start the continue detached: print the task id once it is claimed and return; the result comes as the done line")
	f.harness = fs.String("reviewer-harness", "", "the new reviewer harness")
	f.model = fs.String("reviewer-model", "", "the new reviewer model")
	f.effort = fs.String("reviewer-effort", "", "the new reviewer effort")
	f.decision = fs.String("decision", "", "the decision that backs the lane change")
	f.toBranch = &toBranchFlag{}
	fs.Var(f.toBranch, "to-branch", "land a task held with run --hold as its own commits on a new branch <name> created from the current base, instead of onto the base; the base branch stays untouched")
	f.ontoBranch = &toBranchFlag{}
	fs.Var(f.ontoBranch, "onto-branch", "land a task held with run --hold as its own commits onto the existing local branch <name>, moved by a fast-forward or one merge commit onto its tip; the branch's history is never rewritten and the base branch stays untouched")
	f.quotaOK = fs.String("quota-ok", "", "the user's answer (D-n) to the quota question of this continue: it continues although the lane is under its quota ask line")
	f.sizeOK = fs.String("size-ok", "", "the user's or a delegate's answer (D-n) that lets a task stopped by its size go on; its question starts size: continue T-n:")
	f.fixOK = fs.String("fix-ok", "", "the user's or a delegate's answer (D-n) that lets a task stopped by a blocking verification take one fix round; its question starts fix: continue T-n:")
	f.findings = fs.String("findings", "", "the file holding the blocking findings of a review outside anjir2, for a held ready task with --fix-ok D-n")
	return fs, f
}

// cmdContinue runs a stopped task on from its stage boundary: the plan on
// stdout, or a refusal as the error that becomes exit 1. With --detach it
// starts the same command detached and returns as soon as the child has
// claimed its task.
func cmdContinue(ctx context.Context, args []string) error {
	fs, f := newContinueFlagSet()
	// The flag package's own diagnostics would escape the one-line contract.
	fs.SetOutput(io.Discard)
	pos, err := parseArgs(fs, args)
	if err != nil {
		return errors.New(usageContinue)
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		return errors.New(usageContinue)
	}
	if *f.dryRun && *f.detach {
		// A dry run prints the plan and starts nothing, so it cannot detach.
		return errors.New(usageContinue)
	}
	if f.toBranch.set && strings.TrimSpace(f.toBranch.val) == "" {
		return errors.New(usageContinue)
	}
	if f.ontoBranch.set && strings.TrimSpace(f.ontoBranch.val) == "" {
		return errors.New(usageContinue)
	}
	if f.toBranch.set && f.ontoBranch.set {
		return errors.New(usageContinue)
	}
	// --findings goes only with --fix-ok on a held ready task and with none of
	// the landing, size or reviewer flags, which the outside round never uses.
	set := map[string]bool{}
	fs.Visit(func(fl *flag.Flag) { set[fl.Name] = true })
	if set["findings"] {
		if strings.TrimSpace(*f.findings) == "" || !set["fix-ok"] || strings.TrimSpace(*f.fixOK) == "" {
			return errors.New(usageContinue)
		}
		if set["to-branch"] || set["onto-branch"] || set["size-ok"] || set["reviewer-harness"] || set["reviewer-model"] || set["reviewer-effort"] {
			return errors.New(usageContinue)
		}
	}
	lane := flow.Lane{Harness: *f.harness, Model: *f.model, Effort: *f.effort}
	*f.decision = strings.TrimSpace(*f.decision)
	if lane == (flow.Lane{}) && *f.decision != "" {
		return errors.New(usageContinue)
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	toBranch := strings.TrimSpace(f.toBranch.val)
	ontoBranch := strings.TrimSpace(f.ontoBranch.val)
	findings := strings.TrimSpace(*f.findings)
	if findings != "" {
		// The detached child must read the same file, so the flag carries the
		// absolute path.
		abs, err := filepath.Abs(findings)
		if err != nil {
			return err
		}
		findings = abs
		*f.findings = abs
	}
	opts := app.Opts{Decision: *f.decision, ToBranch: toBranch, OntoBranch: ontoBranch, QuotaOK: strings.TrimSpace(*f.quotaOK), SizeOK: strings.TrimSpace(*f.sizeOK), FixOK: strings.TrimSpace(*f.fixOK), Findings: findings, BuiltinQuota: builtinQuota(), ResultOut: resultOut()}
	if *f.detach {
		err := continueDetach(opts).DetachContinue(ctx, repo, strings.TrimSpace(pos[0]), childArgv("continue", fs, pos), os.Stdout, os.Stderr)
		var exit *app.ChildExitError
		if errors.As(err, &exit) {
			return exitCodeError{code: exit.Code}
		}
		return err
	}
	return continueApp(opts).Continue(ctx, repo, strings.TrimSpace(pos[0]), *f.dryRun, lane, os.Stdout)
}
