package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
)

func init() {
	commands["continue"] = cmdContinue
}

// usageContinue is the one line a bad continue command line returns: one task
// id, an optional --dry-run, and the reviewer lane change with its decision.
const usageContinue = "usage: anjir2 continue T-n [--dry-run] [--reviewer-harness H] [--reviewer-model M] [--reviewer-effort E] [--decision D-n]"

// continueApp builds the App cmdContinue runs on; a test replaces it so the
// command runs in process without a herdr.
var continueApp = func(opts app.Opts) appContinuer { return app.New(opts) }

// appContinuer is the one operation a continue needs from the App.
type appContinuer interface {
	Continue(ctx context.Context, repo, id string, dryRun bool, lane flow.Lane, w io.Writer) error
}

// cmdContinue runs a stopped task on from its stage boundary: the plan on
// stdout, or a refusal as the error that becomes exit 1.
func cmdContinue(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("continue", flag.ContinueOnError)
	// The flag package's own diagnostics would escape the one-line contract.
	fs.SetOutput(io.Discard)
	dryRun := fs.Bool("dry-run", false, "print the plan and change nothing")
	harness := fs.String("reviewer-harness", "", "the new reviewer harness")
	model := fs.String("reviewer-model", "", "the new reviewer model")
	effort := fs.String("reviewer-effort", "", "the new reviewer effort")
	decision := fs.String("decision", "", "the decision that backs the lane change")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return errors.New(usageContinue)
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		return errors.New(usageContinue)
	}
	lane := flow.Lane{Harness: *harness, Model: *model, Effort: *effort}
	*decision = strings.TrimSpace(*decision)
	if lane == (flow.Lane{}) && *decision != "" {
		return errors.New(usageContinue)
	}
	repo, err := repoRoot()
	if err != nil {
		return err
	}
	return continueApp(app.Opts{Decision: *decision, BuiltinQuota: builtinQuota()}).Continue(ctx, repo, strings.TrimSpace(pos[0]), *dryRun, lane, os.Stdout)
}
