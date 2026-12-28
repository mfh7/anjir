package flow

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// returnReq stores laneC as the reviewer of a task whose launch passed over
// laneA and laneB for their quota.
func returnReq() Request {
	r := reviewedReq()
	r.Reviewer, r.ReviewerActor = Lane{Harness: laneC.Harness, Model: laneC.Model}, laneC.Actor
	r.ReviewerBefore = []Lane{laneA, laneB}
	return r
}

// reviewerRuns lists the task's reviewer runs as harness/actor.
func reviewerRuns(t *testing.T, e env, id string) []string {
	t.Helper()
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range runs {
		if r.Role == "code-reviewer" {
			out = append(out, r.Harness+"/"+r.Actor.String)
		}
	}
	return out
}

// TestReviewReturnsToEarlierLane: the review starts on the first lane the launch
// passed over that is usable now, and the other usable ones stand before the
// stored reviewer for the caps and the lane switches of the round.
func TestReviewReturnsToEarlierLane(t *testing.T) {
	const (
		aBack   = "lane review gamma/m-c -> alpha/m-a: quota is back (40 percent left)"
		bBack   = "lane review gamma/m-c -> beta/m-b: quota is back (60 percent left)"
		cleared = "lane review alpha/m-a block of <at> cleared: quota reads 40 percent left"
		overCap = "lane review alpha/m-a -> beta/m-b: 512 changed lines over cap 300"
	)
	both := map[string]int{"alpha/m-a": 40, "beta/m-b": 60}
	onlyA := map[string]int{"alpha/m-a": 40}
	capA := func(e *env, _ *Request, _ *blockLanes) {
		e.project.Models = map[string]config.ModelOverride{"m-a": {MaxChangedLines: 300}}
		e.git.changedLines = 512
	}
	for _, tc := range []struct {
		name   string
		back   map[string]int
		blockA bool
		set    func(*env, *Request, *blockLanes)
		runs   []string
		events []string
	}{
		{name: "the first is usable", back: both, runs: []string{"alpha/"}, events: []string{aBack}},
		{name: "only the second is", back: map[string]int{"beta/m-b": 60}, runs: []string{"beta/act-b"}, events: []string{bBack}},
		{name: "none is", runs: []string{"gamma/act-c"}},
		{name: "no check", back: both, set: func(e *env, _ *Request, _ *blockLanes) { e.deps.LaneReturn = nil }, runs: []string{"gamma/act-c"}},
		{name: "a request without the field", back: both, set: func(_ *env, r *Request, _ *blockLanes) { r.ReviewerBefore = nil }, runs: []string{"gamma/act-c"}},
		{name: "a named reviewer", back: both, set: func(_ *env, r *Request, _ *blockLanes) { r.ReviewerNamed, r.ReviewerNamedBy = "gamma/m-c", "D-7" }, runs: []string{"gamma/act-c"}},
		{name: "a cap waiver", back: both, set: func(_ *env, r *Request, _ *blockLanes) { r.ReviewerOverCap = "D-7" }, runs: []string{"gamma/act-c"}},
		{name: "the first is in its window", back: both, set: func(e *env, _ *Request, _ *blockLanes) {
			e.project.Models = map[string]config.ModelOverride{"m-a": {NotDuring: []string{"Sun-Sat 00:00-23:59 +00:00", "Sun-Sat 00:00-23:59 +01:00"}}}
		}, runs: []string{"beta/act-b"}, events: []string{bBack}},
		{name: "a block that holds", back: both, blockA: true, runs: []string{"beta/act-b"}, events: []string{bBack}},
		{name: "a block a fresh read clears", back: both, blockA: true, set: func(e *env, _ *Request, _ *blockLanes) {
			e.deps.LaneQuota = quotaFor(both)
		}, runs: []string{"alpha/"}, events: []string{aBack, cleared}},
		{name: "the first is over its cap and the stored one empty", back: both, set: func(e *env, r *Request, bl *blockLanes) {
			capA(e, r, bl)
			e.deps.StageQuota = func(_ context.Context, _, _ string, l Lane) error {
				if l.Harness == "gamma" {
					return fmt.Errorf("the lane has %w", ErrLaneEmpty)
				}
				return nil
			}
		}, runs: []string{"beta/act-b"}, events: []string{aBack, overCap}},
		{name: "over its cap with no other one back", back: onlyA, set: capA, runs: []string{"gamma/act-c"},
			events: []string{aBack, "lane review alpha/m-a -> gamma/m-c: 512 changed lines over cap 300"}},
		{name: "blocked during the round", back: onlyA, set: func(_ *env, _ *Request, bl *blockLanes) {
			bl.blocked = map[string]bool{"alpha": true}
		}, runs: []string{"alpha/", "gamma/act-c"}, events: []string{aBack, "lane review alpha/m-a -> gamma/m-c: provider blocked (usage_limit_reached)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bl := &blockLanes{}
			e := blockEnv(t, bl)
			at := ""
			if tc.blockA {
				ended, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")
				at = blockAt(ended)
			}
			e.deps.LaneReturn = quotaFor(tc.back)
			r := returnReq()
			if tc.set != nil {
				tc.set(&e, &r, bl)
			}
			id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			wantStatus(t, e.led, id, "done")
			if got := reviewerRuns(t, e, id); !slices.Equal(got, tc.runs) {
				t.Errorf("reviewer runs = %q, want %q", got, tc.runs)
			}
			var events []string
			for _, line := range tc.events {
				events = append(events, strings.ReplaceAll(line, "<at>", at))
			}
			if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, events) {
				t.Errorf("lane events = %q, want %q", got, events)
			}
		})
	}
}

// TestContinueAfterLaneReturn: the stored request keeps the reviewer of the
// launch, and a continue accepts the checkpoint of the lane the review went back
// to and records that lane's actor.
func TestContinueAfterLaneReturn(t *testing.T) {
	landErr := errors.New("land: git index.lock held (5 tries)")
	// The launch may read the earlier lane again and store it as an alternative
	// with its actor; the recorded one has none.
	withActor := laneA
	withActor.Actor = "act-a"
	for _, tc := range []struct {
		name  string
		first string
		// stop makes the Run stop; free lifts it before the Continue.
		stop, free func(*env, *blockLanes)
		stage      string
		runs       []string
		alts       []Lane
	}{
		{"after an ok review", okVerdict,
			func(e *env, _ *blockLanes) { e.git.landErr = landErr },
			func(e *env, _ *blockLanes) { e.git.landErr = nil },
			"reviewed", []string{"alpha/"}, nil},
		{"after an ok verification", blockVerdict,
			func(e *env, _ *blockLanes) { e.git.landErr = landErr },
			func(e *env, _ *blockLanes) { e.git.landErr = nil },
			"verified", []string{"alpha/", "alpha/"}, nil},
		{"at a blocked verification", blockVerdict,
			func(_ *env, bl *blockLanes) { bl.blockVerify = map[string]bool{"alpha": true} },
			func(_ *env, bl *blockLanes) { bl.blockVerify = nil },
			"fixed", []string{"alpha/act-a", "alpha/act-a", "alpha/act-a"}, []Lane{withActor}},
		{"before the review", okVerdict,
			func(e *env, _ *blockLanes) {
				e.deps.LaneReturn = quotaFor(nil)
				e.deps.StageQuota = func(context.Context, string, string, Lane) error { return errors.New("under its ask line") }
			},
			func(e *env, _ *blockLanes) {
				e.deps.LaneReturn, e.deps.StageQuota = quotaFor(map[string]int{"alpha/m-a": 40}), nil
			},
			"tested", []string{"alpha/act-a"}, []Lane{withActor}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bl := &blockLanes{first: tc.first, second: verifyOK}
			e := blockEnv(t, bl)
			e.herdr.onPrompt = e.workerReportsAgain("fixed it")
			e.deps.LaneReturn = quotaFor(map[string]int{"alpha/m-a": 40})
			tc.stop(&e, bl)
			r := returnReq()
			r.ReviewerAlts = tc.alts
			id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			if err == nil {
				t.Fatal("Run: want a stop")
			}
			if cp, _, err := lastCheckpoint(e.led, id); err != nil || cp.Stage != tc.stage {
				t.Fatalf("checkpoint = %+v, %v, want stage %s", cp, err, tc.stage)
			}
			if stored, _ := storedReq(t, e.led, id); laneID(stored.Reviewer) != laneID(laneC) || len(stored.ReviewerBefore) != 2 {
				t.Fatalf("stored reviewer = %+v after %+v, want the launch's", stored.Reviewer, stored.ReviewerBefore)
			}
			tc.free(&e, bl)
			if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
				t.Fatalf("Continue: %v", err)
			}
			wantStatus(t, e.led, id, "done")
			if got := reviewerRuns(t, e, id); !slices.Equal(got, tc.runs) {
				t.Errorf("reviewer runs = %q, want %q", got, tc.runs)
			}
		})
	}
}
