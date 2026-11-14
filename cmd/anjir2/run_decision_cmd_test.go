package main

import (
	"context"
	"strings"
	"testing"
)

// TestRunDecisionFlagReachesApp: --decision and the guard reach the App; a run
// with only --tier, --facts or the no-* flags has an empty decision.
func TestRunDecisionFlagReachesApp(t *testing.T) {
	f := withRunApp(t)
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	t.Chdir(repo)

	args := []string{"work", "--model", "m1", "--decision", "D-4", "--no-board", "--no-watchdog", "--no-notify"}
	if err := cmdRun(context.Background(), args); err != nil {
		t.Fatalf("cmdRun: %v", err)
	}
	if f.opts.SkipOverrideGuard || f.opts.Decision != "D-4" || f.req.Model != "m1" {
		t.Errorf("opts = %+v, model = %q", f.opts, f.req.Model)
	}
	if err := cmdRun(context.Background(), []string{"work", "--tier", "reviewed"}); err != nil {
		t.Fatalf("cmdRun: %v", err)
	}
	if f.opts.Decision != "" {
		t.Errorf("decision = %q, want empty", f.opts.Decision)
	}
}

// TestUsageNamesDecision: the help text and the run usage line name --decision.
func TestUsageNamesDecision(t *testing.T) {
	if !strings.Contains(usage, "--decision D-n") || !strings.Contains(usage, "required with any") {
		t.Errorf("help lacks the --decision text:\n%s", usage)
	}
	err := cmdRun(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "[--decision D-n]") {
		t.Errorf("run usage line = %v, want [--decision D-n]", err)
	}
}
