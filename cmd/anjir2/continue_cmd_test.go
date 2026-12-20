package main

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// realPath resolves a path's symlinks, so two spellings of one directory
// compare equal.
func realPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return path
}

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

// TestCmdContinueBlankToBranchIsUsage: --to-branch given empty or with only
// blank space, in every flag spelling, is a usage error, before the App is
// built; the flag being absent is not. --onto-branch follows the same rule
// (GitHub #62).
func TestCmdContinueBlankToBranchIsUsage(t *testing.T) {
	t.Chdir(t.TempDir())
	withContinueApp(t, func(app.Opts) appContinuer {
		t.Error("the App was built for a command line that must fail")
		return &fakeContinue{}
	})
	for _, args := range [][]string{
		{"T-1", "--to-branch", " "},
		{"T-1", "--to-branch", ""},
		{"T-1", "--to-branch="},
		{"T-1", "-to-branch="},
		{"T-1", "--onto-branch", " "},
		{"T-1", "--onto-branch", ""},
		{"T-1", "--onto-branch="},
	} {
		if err := cmdContinue(context.Background(), args); err == nil || err.Error() != usageContinue {
			t.Fatalf("cmdContinue(%q) = %v, want %q", args, err, usageContinue)
		}
	}
}

// TestCmdContinueBranchFlagsExclusive: naming both --to-branch and
// --onto-branch is a usage error before the App is built, and a lone
// --onto-branch reaches the App's Opts.
func TestCmdContinueBranchFlagsExclusive(t *testing.T) {
	t.Run("both flags", func(t *testing.T) {
		t.Chdir(t.TempDir())
		withContinueApp(t, func(app.Opts) appContinuer { t.Error("built for a failing line"); return &fakeContinue{} })
		if err := cmdContinue(context.Background(), []string{"T-1", "--to-branch", "feature/x", "--onto-branch", "feature/y"}); err == nil || err.Error() != usageContinue {
			t.Fatalf("both flags = %v, want the usage line", err)
		}
	})
	t.Run("onto reaches the App", func(t *testing.T) {
		t.Chdir(initRepo(t))
		f := &fakeContinue{}
		withContinueApp(t, func(opts app.Opts) appContinuer { f.opts = opts; return f })
		if err := cmdContinue(context.Background(), []string{"T-1", "--onto-branch", " feature/x "}); err != nil {
			t.Fatalf("cmdContinue: %v", err)
		}
		if f.opts.OntoBranch != "feature/x" || f.opts.ToBranch != "" {
			t.Fatalf("opts = to %q, onto %q; want only onto feature/x", f.opts.ToBranch, f.opts.OntoBranch)
		}
	})
}

// fakeDetachContinue records the start cmdContinue asked for instead of
// starting a process, and answers with err.
type fakeDetachContinue struct {
	repo   string
	id     string
	argv   []string
	opts   app.Opts
	err    error
	starts int
}

func (f *fakeDetachContinue) DetachContinue(_ context.Context, repo, id string, argv []string, _, _ io.Writer) error {
	f.repo, f.id, f.argv = repo, id, argv
	f.starts++
	return f.err
}

// withContinueDetach replaces the App a detached continue builds, so
// cmdContinue starts nothing.
func withContinueDetach(t *testing.T) *fakeDetachContinue {
	t.Helper()
	f := &fakeDetachContinue{}
	saved := continueDetach
	continueDetach = func(opts app.Opts) detachContinuer { f.opts = opts; return f }
	t.Cleanup(func() { continueDetach = saved })
	return f
}

// TestContinueDetachChildArgv: the detached child is the parsed command line
// again. The child argv carries every flag the parse set, in Visit order, a --
// before the task, and no detach flag; parsing it back gives the same task and
// flag values.
func TestContinueDetachChildArgv(t *testing.T) {
	repo := initRepo(t)
	t.Chdir(repo)
	det := withContinueDetach(t)
	withContinueApp(t, func(app.Opts) appContinuer {
		t.Error("the detached continue ran the task inline")
		return &fakeContinue{}
	})

	args := []string{"T-1", "--reviewer-harness", "pi", "--reviewer-model", "m", "--decision", "D-9", "--to-branch", "feature/x", "--detach"}
	if err := cmdContinue(context.Background(), args); err != nil {
		t.Fatalf("cmdContinue(%q): %v", args, err)
	}
	want := []string{"continue", "--decision=D-9", "--reviewer-harness=pi", "--reviewer-model=m", "--to-branch=feature/x", "--", "T-1"}
	if !slices.Equal(det.argv, want) {
		t.Fatalf("child argv = %q, want %q", det.argv, want)
	}
	if hasDetachFlag(det.argv) {
		t.Errorf("child argv = %q, want no detach flag", det.argv)
	}
	if det.starts != 1 {
		t.Errorf("detach starts = %d, want 1 (the child must not start another)", det.starts)
	}
	if det.id != "T-1" {
		t.Errorf("detached task = %q, want T-1", det.id)
	}
	if got, want := realPath(det.repo), realPath(repo); got != want {
		t.Errorf("detached repo = %q, want %q", got, want)
	}
	if det.opts.Decision != "D-9" {
		t.Errorf("decision = %q, want D-9", det.opts.Decision)
	}
	if det.opts.ToBranch != "feature/x" {
		t.Errorf("to-branch = %q, want feature/x", det.opts.ToBranch)
	}

	// Parse the child's command line with the continue flags.
	fs, f := newContinueFlagSet()
	pos, err := parseArgs(fs, det.argv[1:])
	if err != nil {
		t.Fatalf("parse child args: %v", err)
	}
	if !slices.Equal(pos, []string{"T-1"}) {
		t.Errorf("child positionals = %q, want T-1", pos)
	}
	if got := (flow.Lane{Harness: *f.harness, Model: *f.model, Effort: *f.effort}); got != (flow.Lane{Harness: "pi", Model: "m"}) {
		t.Errorf("child lane = %+v, want pi/m", got)
	}
	if *f.decision != "D-9" {
		t.Errorf("child decision = %q, want D-9", *f.decision)
	}
	if *f.detach || *f.dryRun {
		t.Errorf("child detach = %v, dry run = %v; want neither", *f.detach, *f.dryRun)
	}

	// The child runs the command line inline: the App gets the same task and
	// lane, and nothing detaches a second time.
	inline := &fakeContinue{}
	withContinueApp(t, func(app.Opts) appContinuer { return inline })
	if err := cmdContinue(context.Background(), det.argv[1:]); err != nil {
		t.Fatalf("child cmdContinue(%q): %v", det.argv[1:], err)
	}
	if inline.gotID != "T-1" || inline.gotDryRun {
		t.Errorf("child id = %q, dry run = %v; want T-1 and no dry run", inline.gotID, inline.gotDryRun)
	}
	if want := (flow.Lane{Harness: "pi", Model: "m"}); inline.gotLane != want {
		t.Errorf("child lane = %+v, want %+v", inline.gotLane, want)
	}
}

// TestContinueDetachOntoChildArgv: --onto-branch survives the detach round
// trip: the child argv carries it, and re-parsing the child's command line
// with the continue flag set restores it (GitHub #62).
func TestContinueDetachOntoChildArgv(t *testing.T) {
	t.Chdir(initRepo(t))
	det := withContinueDetach(t)
	if err := cmdContinue(context.Background(), []string{"T-1", "--onto-branch", "feature/x", "--detach"}); err != nil {
		t.Fatalf("cmdContinue: %v", err)
	}
	if !slices.Contains(det.argv, "--onto-branch=feature/x") || det.opts.OntoBranch != "feature/x" {
		t.Fatalf("child argv = %q, onto %q; want the flag carried", det.argv, det.opts.OntoBranch)
	}
	fs, f := newContinueFlagSet()
	if _, err := parseArgs(fs, det.argv[1:]); err != nil {
		t.Fatalf("parse child args: %v", err)
	}
	if f.ontoBranch.val != "feature/x" || f.toBranch.val != "" {
		t.Fatalf("child flags: onto %q, to %q; want only onto", f.ontoBranch.val, f.toBranch.val)
	}
}

// TestContinueDetachWithDryRunIsUsage: a dry run starts nothing, so it cannot
// detach; the command line is refused before any App is built.
func TestContinueDetachWithDryRunIsUsage(t *testing.T) {
	t.Chdir(initRepo(t))
	det := withContinueDetach(t)
	withContinueApp(t, func(app.Opts) appContinuer {
		t.Error("the App was built for a command line that must fail")
		return &fakeContinue{}
	})
	err := cmdContinue(context.Background(), []string{"T-1", "--detach", "--dry-run"})
	if err == nil || err.Error() != usageContinue {
		t.Fatalf("error = %v, want %q", err, usageContinue)
	}
	if det.starts != 0 {
		t.Errorf("detach starts = %d, want none", det.starts)
	}
}

// TestContinueDetachChildExitCode: a child that stopped before the claim gives
// its exit code, and execute prints nothing more.
func TestContinueDetachChildExitCode(t *testing.T) {
	t.Chdir(initRepo(t))
	det := withContinueDetach(t)
	det.err = &app.ChildExitError{Code: 2}

	var code int
	stdout, stderr := capture(t, func() { code = execute([]string{"continue", "T-1", "--detach"}) })
	if code != 2 {
		t.Errorf("execute = %d, want the child's 2", code)
	}
	if stdout != "" || stderr != "" {
		t.Errorf("execute printed %q and %q, want nothing more", stdout, stderr)
	}
}

// TestCmdContinuePassesQuotaOK: --quota-ok is allowed without a lane flag,
// reaches the App's answer, and reaches the detached child's argv.
func TestCmdContinuePassesQuotaOK(t *testing.T) {
	t.Run("inline", func(t *testing.T) {
		t.Chdir(initRepo(t))
		f := &fakeContinue{}
		withContinueApp(t, func(opts app.Opts) appContinuer { f.opts = opts; return f })

		if err := cmdContinue(context.Background(), []string{"T-1", "--quota-ok", "D-2"}); err != nil {
			t.Fatalf("cmdContinue: %v", err)
		}
		if f.opts.QuotaOK != "D-2" {
			t.Fatalf("quota-ok = %q, want D-2", f.opts.QuotaOK)
		}
		if f.gotLane != (flow.Lane{}) {
			t.Fatalf("lane = %+v, want none", f.gotLane)
		}
	})
	t.Run("detach", func(t *testing.T) {
		repo := initRepo(t)
		t.Chdir(repo)
		det := withContinueDetach(t)
		withContinueApp(t, func(app.Opts) appContinuer {
			t.Error("the detached continue ran the task inline")
			return &fakeContinue{}
		})

		if err := cmdContinue(context.Background(), []string{"T-1", "--quota-ok", "D-2", "--detach"}); err != nil {
			t.Fatalf("cmdContinue: %v", err)
		}
		if !slices.Contains(det.argv, "--quota-ok=D-2") {
			t.Fatalf("child argv = %q, want --quota-ok=D-2", det.argv)
		}
		if det.opts.QuotaOK != "D-2" {
			t.Fatalf("detach quota-ok = %q, want D-2", det.opts.QuotaOK)
		}
	})
}

// TestCmdContinuePassesSizeOK: --size-ok is allowed without a lane flag,
// reaches the App's answer, and reaches the detached child's argv.
func TestCmdContinuePassesSizeOK(t *testing.T) {
	t.Run("inline", func(t *testing.T) {
		t.Chdir(initRepo(t))
		f := &fakeContinue{}
		withContinueApp(t, func(opts app.Opts) appContinuer { f.opts = opts; return f })

		if err := cmdContinue(context.Background(), []string{"T-1", "--size-ok", "D-2"}); err != nil {
			t.Fatalf("cmdContinue: %v", err)
		}
		if f.opts.SizeOK != "D-2" {
			t.Fatalf("size-ok = %q, want D-2", f.opts.SizeOK)
		}
		if f.gotLane != (flow.Lane{}) {
			t.Fatalf("lane = %+v, want none", f.gotLane)
		}
	})
	t.Run("detach", func(t *testing.T) {
		repo := initRepo(t)
		t.Chdir(repo)
		det := withContinueDetach(t)
		withContinueApp(t, func(app.Opts) appContinuer {
			t.Error("the detached continue ran the task inline")
			return &fakeContinue{}
		})

		if err := cmdContinue(context.Background(), []string{"T-1", "--size-ok", "D-2", "--detach"}); err != nil {
			t.Fatalf("cmdContinue: %v", err)
		}
		if !slices.Contains(det.argv, "--size-ok=D-2") {
			t.Fatalf("child argv = %q, want --size-ok=D-2", det.argv)
		}
		if det.opts.SizeOK != "D-2" {
			t.Fatalf("detach size-ok = %q, want D-2", det.opts.SizeOK)
		}
	})
}
