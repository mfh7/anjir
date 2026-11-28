package flow

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow/internal/plan"
)

// TestBriefRoundSwitchesLaneOnProviderBlock: a blocked brief reviewer moves the
// brief round to the next brief alternative, and the task's request keeps its own
// reviewer fields.
func TestBriefRoundSwitchesLaneOnProviderBlock(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := blockEnv(t, bl)
	r := briefReq()
	r.BriefReviewer = laneA
	r.BriefAlts = []Lane{laneB}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want %v", bl.launched, want)
	}
	want := "lane brief alpha/m-a -> beta/m-b: provider blocked (usage_limit_reached)"
	if got := eventLines(t, e.led, id, "lane"); len(got) != 1 || got[0] != want {
		t.Fatalf("lane events = %q, want %q", got, want)
	}
	stored := storedRequest(t, e, id)
	if stored.Reviewer != (Lane{}) || !slices.Equal(stored.BriefAlts, []Lane{laneB}) {
		t.Fatalf("stored request = %+v, want no reviewer and the alternatives unchanged", stored)
	}
}

// TestBriefRoundNoLaneLeftStopsOutside: every lane blocked stops the task
// outside, and the reason names each tried lane.
func TestBriefRoundNoLaneLeftStopsOutside(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true, "beta": true, "gamma": true}}
	e := blockEnv(t, bl)
	r := briefReq()
	r.BriefReviewer = laneA
	r.BriefAlts = []Lane{laneB, laneC}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err == nil {
		t.Fatal("Run succeeded; want a stop with no lane left")
	}
	want := "provider error: usage_limit_reached; no reviewer lane left (tried: alpha/m-a, beta/m-b, gamma/m-c); worktree kept"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want %q", err, want)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != "outside" {
		t.Fatalf("cause = %q, want outside", got)
	}
	if want := []string{"alpha/m-a", "beta/m-b", "gamma/m-c"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want each lane once %v", bl.launched, want)
	}
}

// TestBriefRoundSkipsNotDuringLane: an alternative inside its not_during
// window is skipped for the next one.
func TestBriefRoundSkipsNotDuringLane(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := blockEnv(t, bl)
	e.project.Models = map[string]config.ModelOverride{
		"m-b": {NotDuring: []string{windowAroundNow()}},
	}
	r := briefReq()
	r.BriefReviewer = laneA
	r.BriefAlts = []Lane{laneB, laneC}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "gamma/m-c"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the off lane skipped %v", bl.launched, want)
	}
}

// TestBriefRoundWithoutAltsStopsAsToday: a brief round with no alternatives
// keeps the stop reason and cause of the code-review round.
func TestBriefRoundWithoutAltsStopsAsToday(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"other": true}}
	e := blockEnv(t, bl)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, briefReq())
	if err == nil {
		t.Fatal("Run succeeded; want the brief round's provider block to stop the task")
	}
	want := "provider error: usage_limit_reached; worktree kept"
	if !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "no reviewer lane left") {
		t.Fatalf("err = %q, want the exact reason %q", err, want)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
		t.Fatalf("lane events = %q, want none", got)
	}
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != "outside" {
		t.Fatalf("cause = %q, want outside", got)
	}
}

// TestBriefRoundRetriesOnBriefAltsNotReviewers: on a reviewed run a blocked
// brief lane moves to the brief seat's next lane, never to the run reviewer's
// alternatives, and the review still runs on the reviewer's lane.
func TestBriefRoundRetriesOnBriefAltsNotReviewers(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := blockEnv(t, bl)
	r := briefReq()
	r.Tier = TierReviewed
	r.Reviewer, r.ReviewerAlts = laneC, []Lane{laneB}
	r.BriefReviewer, r.BriefAlts = laneA, []Lane{laneC}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "gamma/m-c", "gamma/m-c"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the brief on alpha then gamma (its own alternative) and the review on gamma %v", bl.launched, want)
	}
	if stored := storedRequest(t, e, id); !slices.Equal(stored.ReviewerAlts, []Lane{laneB}) {
		t.Fatalf("stored ReviewerAlts = %+v, want the reviewer's own %+v", stored.ReviewerAlts, []Lane{laneB})
	}
}

// TestBriefRoundIgnoresNamedReviewer: on a reviewed run the command line named
// the reviewer, not the brief lane, so a stored block on that lane still skips
// it in the brief round, while the review starts on it inside its block.
func TestBriefRoundIgnoresNamedReviewer(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	seedLaneBlock(t, e, laneA, "usage_limit_reached")
	r := briefReq()
	r.Tier = TierReviewed
	r.Reviewer, r.ReviewerNamed, r.ReviewerNamedBy = laneA, laneID(laneA), "D-1"
	r.BriefReviewer, r.BriefAlts = laneA, []Lane{laneB}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"beta/m-b", "alpha/m-a"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the brief moved to beta and the named review on alpha %v", bl.launched, want)
	}
}

// TestSpecChildInheritsBriefLane: a spec child takes its parent's brief lane
// and brief alternatives, which the brief-reviewer seat chose, and its
// reviewer lane as its own.
func TestSpecChildInheritsBriefLane(t *testing.T) {
	parent := specReq()
	parent.Reviewer, parent.ReviewerAlts = laneC, []Lane{laneB}
	parent.BriefReviewer, parent.BriefAlts = laneA, []Lane{laneB, laneC}
	child, err := childRequest("T-1", parent, config.Project{}, "spec", plan.Ticket{ID: "a", Title: "A", Prompt: "do a"})
	if err != nil {
		t.Fatalf("childRequest: %v", err)
	}
	if child.BriefReviewer != laneA || !slices.Equal(child.BriefAlts, []Lane{laneB, laneC}) {
		t.Fatalf("child brief = %+v %+v, want the parent's %+v %+v", child.BriefReviewer, child.BriefAlts, laneA, parent.BriefAlts)
	}
	if child.Reviewer != laneC || !slices.Equal(child.ReviewerAlts, []Lane{laneB}) {
		t.Fatalf("child reviewer = %+v %+v, want the parent's", child.Reviewer, child.ReviewerAlts)
	}
}
