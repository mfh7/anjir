package main

import (
	"context"
	"io"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// withContinueApp replaces the App cmdContinue builds for the rest of the
// test, so the command runs in process without a herdr.
func withContinueApp(t *testing.T, build func(app.Opts) appContinuer) {
	t.Helper()
	saved := continueApp
	continueApp = build
	t.Cleanup(func() { continueApp = saved })
}

// fakeContinue is an appContinuer that records the command line it was given.
type fakeContinue struct {
	gotID     string
	gotDryRun bool
	gotLane   flow.Lane
	opts      app.Opts
}

func (f *fakeContinue) Continue(_ context.Context, _, id string, dryRun bool, lane flow.Lane, _ io.Writer) error {
	f.gotID, f.gotDryRun, f.gotLane = id, dryRun, lane
	return nil
}

// TestCmdContinueReviewerFlagsReachTheApp: the four reviewer flags and
// --dry-run reach the App call.
func TestCmdContinueReviewerFlagsReachTheApp(t *testing.T) {
	t.Chdir(initRepo(t))
	f := &fakeContinue{}
	withContinueApp(t, func(opts app.Opts) appContinuer { f.opts = opts; return f })

	err := cmdContinue(context.Background(), []string{"T-1", "--dry-run", "--reviewer-harness", "other", "--reviewer-model", "rev2", "--reviewer-effort", "high", "--decision", "D-7"})
	if err != nil {
		t.Fatalf("cmdContinue: %v", err)
	}
	if f.gotID != "T-1" || !f.gotDryRun {
		t.Fatalf("id = %q, dry run = %v; want T-1 and a dry run", f.gotID, f.gotDryRun)
	}
	if want := (flow.Lane{Harness: "other", Model: "rev2", Effort: "high"}); f.gotLane != want {
		t.Fatalf("lane = %+v, want %+v", f.gotLane, want)
	}
	if f.opts.Decision != "D-7" {
		t.Fatalf("decision = %q, want D-7", f.opts.Decision)
	}
}

// TestCmdContinueDecisionWithoutReviewerFlagIsUsage: --decision alone is a
// usage error, before the App is built.
func TestCmdContinueDecisionWithoutReviewerFlagIsUsage(t *testing.T) {
	t.Chdir(t.TempDir())
	withContinueApp(t, func(app.Opts) appContinuer {
		t.Error("the App was built for a command line that must fail")
		return &fakeContinue{}
	})
	err := cmdContinue(context.Background(), []string{"T-1", "--decision", "D-7"})
	if err == nil || err.Error() != usageContinue {
		t.Fatalf("error = %v, want %q", err, usageContinue)
	}
}
