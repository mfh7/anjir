package flow

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// laneA2 runs the model of laneA on another harness, as a second account does.
var laneA2 = Lane{Harness: "beta", Model: "m-a", Effort: "low", Actor: "act-2"}

// emptyAt refuses the lanes named "<stage> <harness>" as lanes at 0 percent.
func emptyAt(rounds ...string) func(context.Context, string, string, Lane) error {
	return func(_ context.Context, _, stage string, l Lane) error {
		if slices.Contains(rounds, stage+" "+l.Harness) {
			return fmt.Errorf("the lane has %w", ErrLaneEmpty)
		}
		return nil
	}
}

// TestVerificationMovesWithinTheModel: the verification leaves a lane at 0
// percent or with a provider block for another lane of the same model, goes back
// to an earlier one that has quota again, and never runs on another model.
func TestVerificationMovesWithinTheModel(t *testing.T) {
	const (
		empty   = "lane verification alpha/m-a -> beta/m-a: 0 percent left"
		blocked = "lane verification alpha/m-a -> beta/m-a: provider blocked (usage_limit_reached)"
		back    = "lane verification beta/m-a -> alpha/m-a: quota is back (40 percent left)"
		left    = "lane review alpha/m-a -> beta/m-a: 0 percent left"
	)
	onA := []string{"alpha/act-1", "alpha/act-1"}
	aThenB := []string{"alpha/act-1", "beta/act-2"}
	passedOver := func(_ *env, r *Request) {
		r.ReviewerBefore, r.Reviewer, r.ReviewerActor = []Lane{r.Reviewer}, laneA2, "act-2"
		r.ReviewerBefore[0].Actor, r.ReviewerAlts = "act-1", nil
	}
	nextFirst := func(_ *env, r *Request) { r.ReviewerAlts = []Lane{laneA2, laneC} }
	for _, tc := range []struct {
		name   string
		empty  []string        // rounds a lane has 0 percent left in
		block  map[string]bool // harnesses blocked during the verification
		back   map[string]int  // lanes readable again once the fix starts
		set    func(*env, *Request)
		runs   []string
		events []string
		stop   string
	}{
		{name: "nothing to leave", runs: onA},
		{name: "0 percent", empty: []string{"verification alpha"}, runs: aThenB, events: []string{empty}},
		{name: "a provider block", block: map[string]bool{"alpha": true}, runs: []string{"alpha/act-1", "alpha/act-1", "beta/act-2"}, events: []string{blocked}},
		{name: "every lane of the model at 0 percent", empty: []string{"verification alpha", "verification beta"}, runs: onA[:1], events: []string{empty},
			stop: "no reviewer lane started: alpha/m-a: 0 percent left, beta/m-a: 0 percent left; worktree kept"},
		{name: "over the cap and inside the window", empty: []string{"verification alpha"}, set: func(e *env, r *Request) {
			// The review itself runs on a waiver outside the window.
			again := e.herdr.onPrompt
			r.ReviewerOverCap = "D-7"
			e.git.changedLines = 512
			e.project.Models = map[string]config.ModelOverride{"m-a": {MaxChangedLines: 300}}
			e.herdr.onPrompt = func(text string) {
				e.project.Models["m-a"] = config.ModelOverride{MaxChangedLines: 300, NotDuring: []string{"Sun-Sat 00:00-23:59 +00:00", "Sun-Sat 00:00-23:59 +01:00"}}
				again(text)
			}
		}, runs: aThenB, events: []string{"lane review alpha/m-a kept over cap 300 (512 lines) by D-7", empty}},
		{name: "back to the lane the review left", set: nextFirst, empty: []string{"review alpha"}, back: map[string]int{"alpha/m-a": 40},
			runs: []string{"beta/act-2", "alpha/act-1"}, events: []string{left, back}},
		{name: "the lane the review left stays empty", set: nextFirst, empty: []string{"review alpha"},
			runs: []string{"beta/act-2", "beta/act-2"}, events: []string{left}},
		{name: "back to the lane the launch passed over", set: passedOver, back: map[string]int{"alpha/m-a": 40},
			runs: []string{"beta/act-2", "alpha/act-1"}, events: []string{back}},
		{name: "back and blocked again", set: passedOver, back: map[string]int{"alpha/m-a": 40}, block: map[string]bool{"alpha": true},
			runs: []string{"beta/act-2", "alpha/act-1", "beta/act-2"}, events: []string{back, blocked}},
		{name: "0 percent after the review went back", set: func(e *env, r *Request) {
			passedOver(e, r)
			r.Reviewer.Actor = "" // the request names the reviewer's actor beside it
			e.deps.LaneReturn = quotaFor(map[string]int{"alpha/m-a": 40})
		}, empty: []string{"verification alpha"}, runs: aThenB,
			events: []string{"lane review beta/m-a -> alpha/m-a: quota is back (40 percent left)", empty}},
		{name: "0 percent with no usable lane of the model", set: passedOver, empty: []string{"verification beta"},
			runs: []string{"beta/act-2"}, stop: "no reviewer lane started: quota: the lane has 0 percent left"},
		{name: "another harness without a model name", empty: []string{"verification alpha"}, set: func(_ *env, r *Request) {
			r.Reviewer.Model, r.ReviewerAlts = "", []Lane{{Harness: "beta", Actor: "act-2"}}
		}, runs: onA[:1], stop: "no reviewer lane started: quota: the lane has 0 percent left"},
		{name: "a stored request without the reviewer's lane", empty: []string{"verification beta"}, set: func(e *env, r *Request) {
			again, other := e.herdr.onPrompt, *r
			other.Reviewer, other.ReviewerAlts = Lane{Harness: "gamma", Model: "m-a"}, []Lane{laneA2}
			e.herdr.onPrompt = func(text string) {
				if err := e.led.SetTaskRequest("T-1", mustJSON(t, other), filepath.Join(e.project.WorktreesDir, "T-1")); err != nil {
					t.Error(err)
				}
				again(text)
			}
		}, runs: onA},
		{name: "an earlier lane of another model", set: func(_ *env, r *Request) { r.ReviewerBefore = []Lane{laneC} }, back: map[string]int{"gamma/m-c": 90}, runs: onA},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := blockEnv(t, &blockLanes{first: blockVerdict, second: verifyOK, blockVerify: tc.block})
			e.deps.StageQuota = emptyAt(tc.empty...)
			again, now := e.workerReportsAgain("fixed it"), map[string]int{}
			e.deps.LaneReturn = quotaFor(now)
			e.herdr.onPrompt = func(text string) {
				for lane, percent := range tc.back {
					now[lane] = percent
				}
				again(text)
			}
			r := blockReq(laneC, laneA2)
			r.ReviewerActor = "act-1"
			if tc.set != nil {
				tc.set(&e, &r)
			}
			id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			if (err != nil) != (tc.stop != "") {
				t.Fatalf("Run: %v, want stop %q", err, tc.stop)
			}
			if got := reviewerRuns(t, e, id); !slices.Equal(got, tc.runs) {
				t.Errorf("reviewer runs = %q, want %q", got, tc.runs)
			}
			if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, tc.events) {
				t.Errorf("lane events = %q, want %q", got, tc.events)
			}
			if tc.stop != "" {
				wantStatus(t, e.led, id, "stopped")
				if got := eventLines(t, e.led, id, "escalate"); len(got) != 1 || !strings.HasPrefix(got[0], tc.stop) {
					t.Errorf("escalate = %q, want %q", got, tc.stop)
				}
				return
			}
			wantStatus(t, e.led, id, "done")
			cp, _, err := lastCheckpoint(e.led, id)
			if last := tc.runs[len(tc.runs)-1]; err != nil || cp.Stage != "verified" || !strings.HasPrefix(last, cp.Harness+"/") {
				t.Errorf("checkpoint = %+v, %v; want verified by %s", cp, err, last)
			}
		})
	}
}

// TestContinueVerifiesWithinTheModel: a continue moves its verification as a run
// does, and accepts the checkpoint of the lane that verified.
func TestContinueVerifiesWithinTheModel(t *testing.T) {
	for _, tc := range []struct {
		name  string
		empty []string // at the first run
		land  bool     // the first run stops at its landing
		stage string
		runs  []string
	}{
		{"at the verification", []string{"verification alpha", "verification beta"}, false, "fixed", []string{"alpha/act-1", "beta/act-2"}},
		{"after a moved verification", []string{"verification alpha"}, true, "verified", []string{"alpha/act-1", "beta/act-2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := blockEnv(t, &blockLanes{first: blockVerdict, second: verifyOK})
			e.herdr.onPrompt = e.workerReportsAgain("fixed it")
			e.deps.StageQuota = emptyAt(tc.empty...)
			if tc.land {
				e.git.landErr = errors.New("land: git index.lock held (5 tries)")
			}
			r := blockReq(laneC, laneA2)
			r.ReviewerActor = "act-1"
			id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			if err == nil {
				t.Fatal("Run: want a stop")
			}
			if cp, _, err := lastCheckpoint(e.led, id); err != nil || cp.Stage != tc.stage {
				t.Fatalf("checkpoint = %+v, %v, want stage %s", cp, err, tc.stage)
			}
			e.git.landErr = nil
			e.deps.StageQuota = emptyAt("verification alpha")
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
