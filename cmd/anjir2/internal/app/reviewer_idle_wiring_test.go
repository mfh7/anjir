package app

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestFlowDepsReviewerIdleStallOn: the production wiring turns the reviewer's
// pane idle rule on and leaves ReviewerActivity unset, so the rule is the only
// stall source of a reviewer wait.
func TestFlowDepsReviewerIdleStallOn(t *testing.T) {
	repo := t.TempDir()
	l := mustLedger(t, repo)
	d, err := New(Opts{}).flowDeps(l, repo, config.Project{}, nil)
	if err != nil {
		t.Fatalf("flowDeps: %v", err)
	}
	if !d.ReviewerIdleStall {
		t.Fatal("ReviewerIdleStall is off; want the reviewer pane idle rule on")
	}
	if d.ReviewerActivity != nil {
		t.Fatal("ReviewerActivity is set; want it unset so the pane rule reads the pane")
	}
}
