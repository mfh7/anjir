package main

import (
	"context"
	"testing"
)

// TestRunSeatFlagReachesApp: --seat names the writer seat of the request, and
// --tier marks the tier as forced; without --tier the tier is not forced.
func TestRunSeatFlagReachesApp(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	f := withRunApp(t)
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	t.Chdir(repo)

	if err := cmdRun(context.Background(), []string{"write docs", "--seat", "doc-writer", "--tier", "reviewed"}); err != nil {
		t.Fatalf("cmdRun: %v", err)
	}
	if f.req.Seat != "doc-writer" || !f.req.TierForced {
		t.Errorf("seat = %q, forced = %v, want doc-writer and forced", f.req.Seat, f.req.TierForced)
	}
	if err := cmdRun(context.Background(), []string{"write docs"}); err != nil {
		t.Fatalf("cmdRun: %v", err)
	}
	if f.req.Seat != "" || f.req.TierForced {
		t.Errorf("seat = %q, forced = %v, want the defaults", f.req.Seat, f.req.TierForced)
	}
}
