package main

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// TestCmdContinuePassesFixOK: --fix-ok is allowed without a lane flag,
// reaches the App's answer and the detached child's argv, and the usage text
// and the help name it.
func TestCmdContinuePassesFixOK(t *testing.T) {
	for _, want := range []string{"[--size-ok D-n] [--fix-ok D-n]", "--fix-ok D-n gives a task stopped by a blocking verification one fix round", "(question: fix: continue T-n:)"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q", want)
		}
	}
	if !strings.HasSuffix(usageContinue, "[--size-ok D-n] [--fix-ok D-n] [--to-branch <name>] [--onto-branch <name>]") {
		t.Errorf("usageContinue = %q, want --onto-branch last, after --to-branch", usageContinue)
	}
	t.Run("inline", func(t *testing.T) {
		t.Chdir(initRepo(t))
		f := &fakeContinue{}
		withContinueApp(t, func(opts app.Opts) appContinuer { f.opts = opts; return f })
		if err := cmdContinue(context.Background(), []string{"T-1", "--fix-ok", " D-2 "}); err != nil {
			t.Fatalf("cmdContinue: %v", err)
		}
		if f.opts.FixOK != "D-2" {
			t.Fatalf("fix-ok = %q, want D-2", f.opts.FixOK)
		}
	})
	t.Run("detach", func(t *testing.T) {
		t.Chdir(initRepo(t))
		det := withContinueDetach(t)
		withContinueApp(t, func(app.Opts) appContinuer {
			t.Error("the detached continue ran the task inline")
			return &fakeContinue{}
		})
		if err := cmdContinue(context.Background(), []string{"T-1", "--fix-ok", "D-2", "--detach"}); err != nil {
			t.Fatalf("cmdContinue: %v", err)
		}
		if !slices.Contains(det.argv, "--fix-ok=D-2") || det.opts.FixOK != "D-2" {
			t.Fatalf("child argv = %q, fix-ok %q; want --fix-ok=D-2", det.argv, det.opts.FixOK)
		}
	})
}
