package main

import (
	"context"
	"testing"
)

// TestCmdRunPassesQuotaOK: --quota-ok reaches the App, with no lane flag
// beside it.
func TestCmdRunPassesQuotaOK(t *testing.T) {
	f := withRunApp(t)
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	t.Chdir(repo)

	args := []string{"work", "--quota-ok", "D-4", "--no-board", "--no-watchdog", "--no-notify"}
	if err := cmdRun(context.Background(), args); err != nil {
		t.Fatalf("cmdRun: %v", err)
	}
	if f.opts.QuotaOK != "D-4" {
		t.Errorf("quota-ok = %q, want D-4", f.opts.QuotaOK)
	}
}
