package flow

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestBriefRoundSwitchesLaneOnProviderBlock: a blocked brief reviewer moves the
// brief round to the next alternative, and the task's request keeps its own
// reviewer fields.
func TestBriefRoundSwitchesLaneOnProviderBlock(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := blockEnv(t, bl)
	r := briefReq()
	r.BriefReviewer = laneA
	r.ReviewerAlts = []Lane{laneB}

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
	if stored.Reviewer != (Lane{}) || !slices.Equal(stored.ReviewerAlts, []Lane{laneB}) {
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
	r.ReviewerAlts = []Lane{laneB, laneC}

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
	r.ReviewerAlts = []Lane{laneB, laneC}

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
