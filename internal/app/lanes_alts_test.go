package app

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// altsOf resolves e's request and returns the resolved request's reviewer
// alternatives.
func altsOf(t *testing.T, e *specResolveEnv) []flow.Lane {
	t.Helper()
	e.req.Tier = flow.TierReviewed
	req, err := e.resolve(t)
	if err != nil {
		t.Fatalf("resolveRequest: %v", err)
	}
	return req.ReviewerAlts
}

// TestResolveRequestReviewerAltsExcludeWriterModel: the alternatives are the
// seat lane (none here) then the roster lanes, minus the writer's model, the
// chosen lane, and duplicates, in order.
func TestResolveRequestReviewerAltsExcludeWriterModel(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.p.Roster = []config.Lane{
		{Harness: "pi", Model: "m1"},                      // the writer's model: dropped
		{Harness: "codex", Model: "rev", Effort: "low"},   // the chosen lane: dropped
		{Harness: "other", Model: "other-m", Effort: "d"}, // first that fits
		{Harness: "third", Model: "third-m"},              // second
		{Harness: "other", Model: "other-m"},              // duplicate: dropped
	}
	alts := altsOf(t, e)
	want := []flow.Lane{{Harness: "other", Model: "other-m", Effort: "d"}, {Harness: "third", Model: "third-m"}}
	if len(alts) != len(want) {
		t.Fatalf("ReviewerAlts = %+v, want %+v", alts, want)
	}
	for i := range want {
		if alts[i] != want[i] {
			t.Fatalf("ReviewerAlts[%d] = %+v, want %+v (all: %+v)", i, alts[i], want[i], alts)
		}
	}
}

// TestReviewerAltsActorBackedSeatLane: the reviewer seat's own lane is built
// by the existing resolver, so an actor-backed seat lane keeps the actor's
// workstation and carries the seat's actor.
func TestReviewerAltsActorBackedSeatLane(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.p.Actors = []config.Actor{{Name: "SeatActor", Model: "seat-model", Workstations: []string{"pi"}}}
	e.p.Seats = map[string]config.SeatOverride{"code-reviewer": {Actor: "SeatActor"}}
	e.req.Reviewer = flow.Lane{Harness: "codex", Model: "rev"}

	alts := altsOf(t, e)
	want := flow.Lane{Harness: "pi", Model: "seat-model", Actor: "SeatActor"}
	if len(alts) != 1 || alts[0] != want {
		t.Fatalf("ReviewerAlts = %+v, want [%+v]", alts, want)
	}
}
