package flow

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// reviewRuns lists the reviewer runs of a task as harness/model/status.
func reviewRuns(t *testing.T, l *ledger.Ledger, id string) []string {
	t.Helper()
	runs, err := l.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}
	var out []string
	for _, r := range runs {
		if r.Role == "code-reviewer" {
			out = append(out, r.Harness+"/"+r.Model+"/"+r.Status)
		}
	}
	return out
}

func TestNamedLaneStartsInsideBlock(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	at, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")
	r := blockReq()
	r.ReviewerNamed, r.ReviewerNamedBy = "alpha/m-a", "D-7"

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the named lane to start %v", bl.launched, want)
	}
	want := []string{"lane review alpha/m-a started inside the provider block of " + blockAt(at) + " (usage_limit_reached): named by D-7"}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want %q", got, want)
	}
}

func TestNamedLaneBlockedLiveMovesOn(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := blockEnv(t, bl)
	at, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")
	r := blockReq(laneB)
	r.ReviewerNamed, r.ReviewerNamedBy = "alpha/m-a", "D-7"

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want %v", bl.launched, want)
	}
	want := []string{
		"lane review alpha/m-a started inside the provider block of " + blockAt(at) + " (usage_limit_reached): named by D-7",
		"lane review alpha/m-a -> beta/m-b: provider blocked (usage_limit_reached)",
	}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want %q", got, want)
	}
	if got := eventLines(t, e.led, id, "escalate"); len(got) != 0 {
		t.Fatalf("escalate events = %q, want none", got)
	}
}

func TestNamedLaneOtherBlocksStillSkip(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := blockEnv(t, bl)
	at, _ := seedLaneBlock(t, e, laneB, "usage_limit_reached")
	r := blockReq(laneB, laneC)
	r.ReviewerNamed, r.ReviewerNamedBy = "alpha/m-a", "D-7"

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "gamma/m-c"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want beta skipped %v", bl.launched, want)
	}
	got := eventLines(t, e.led, id, "lane")
	want := "lane review beta/m-b skipped: provider blocked at " + blockAt(at) + " (usage_limit_reached)"
	if !slices.Contains(got, want) {
		t.Fatalf("lane events = %q, want %q", got, want)
	}
	for _, line := range got {
		if strings.Contains(line, "started inside") {
			t.Fatalf("lane events = %q, want no started-inside line: the named lane has no block", got)
		}
	}
}

func TestUnnamedLaneStillSkipped(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	at, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")
	r := blockReq(laneB)
	r.ReviewerNamed, r.ReviewerNamedBy = "beta/m-b", "D-7"

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want only the next lane %v", bl.launched, want)
	}
	want := []string{
		"lane review alpha/m-a skipped: provider blocked at " + blockAt(at) + " (usage_limit_reached)",
		"lane review alpha/m-a -> beta/m-b: provider blocked (usage_limit_reached)",
	}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want %q", got, want)
	}
}

func TestNamedLaneBriefRound(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	at, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")
	r := briefReq()
	r.BriefReviewer = laneA
	r.ReviewerAlts = []Lane{laneB}
	r.ReviewerNamed, r.ReviewerNamedBy = "alpha/m-a", "D-7"

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the brief on the named lane %v", bl.launched, want)
	}
	want := []string{"lane brief alpha/m-a started inside the provider block of " + blockAt(at) + " (usage_limit_reached): named by D-7"}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want %q", got, want)
	}
}

func TestNamedLaneSetByContinue(t *testing.T) {
	t.Run("a kept lane is named", func(t *testing.T) {
		e := newEnv(t)
		id := seedTestedReviewed(t, &e)
		seedLaneBlock(t, e, laneOverride, "usage_limit_reached")
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

		opts := ContinueOptions{Reviewer: laneOverride, Named: "other/new-model", Decision: "D-7"}
		if _, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, opts); err != nil {
			t.Fatalf("ContinueWith: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		stored, _ := storedReq(t, e.led, id)
		if stored.ReviewerNamed != "other/new-model" || stored.ReviewerNamedBy != "D-7" {
			t.Fatalf("stored name = %q by %q, want other/new-model by D-7", stored.ReviewerNamed, stored.ReviewerNamedBy)
		}
		if want := []string{"other/new-model/done"}; !slices.Equal(reviewRuns(t, e.led, id), want) {
			t.Fatalf("reviewer runs = %v, want the review on the named lane", reviewRuns(t, e.led, id))
		}
	})
	t.Run("a fallback clears the stored name", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		r := reviewedReq()
		r.ReviewerNamed, r.ReviewerNamedBy = "other/old-model", "D-5"
		id, _ := seedStopped(t, e, r)
		addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
		addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
		at, _ := seedLaneBlock(t, e, laneOverride, "usage_limit_reached")

		opts := ContinueOptions{Reviewer: laneOverride, Named: "", Decision: "D-7"}
		_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, opts)
		if err == nil {
			t.Fatal("ContinueWith succeeded; want the stored block to skip the only lane")
		}
		if want := "other/new-model skipped by the provider block of " + blockAt(at) + " (usage_limit_reached)"; !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want %q", err, want)
		}
		stored, _ := storedReq(t, e.led, id)
		if stored.Reviewer != laneOverride {
			t.Fatalf("stored reviewer = %+v, want %+v", stored.Reviewer, laneOverride)
		}
		if stored.ReviewerNamed != "" || stored.ReviewerNamedBy != "" {
			t.Fatalf("stored name = %q by %q, want it cleared by the fallback", stored.ReviewerNamed, stored.ReviewerNamedBy)
		}
	})
}

func TestNamedLaneStillCapped(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	e.project.Models = map[string]config.ModelOverride{"m-a": {MaxChangedLines: 100}}
	e.git.changedLines = 512
	seedLaneBlock(t, e, laneA, "usage_limit_reached")
	r := blockReq(laneB)
	r.ReviewerNamed, r.ReviewerNamedBy = "alpha/m-a", "D-7"

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the cap to move off the named lane %v", bl.launched, want)
	}
	want := []string{"lane review alpha/m-a -> beta/m-b: 512 changed lines over cap 100"}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want %q", got, want)
	}
}

func TestNoLaneStartedStopText(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	atA, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")
	atB, _ := seedLaneBlock(t, e, laneB, "usage_limit_reached")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err == nil {
		t.Fatal("Run succeeded; want a stop with no lane started")
	}
	want := "no reviewer lane started: alpha/m-a skipped by the provider block of " + blockAt(atA) +
		" (usage_limit_reached), beta/m-b skipped by the provider block of " + blockAt(atB) +
		" (usage_limit_reached); worktree kept"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if strings.Contains(err.Error(), "provider error:") {
		t.Fatalf("err = %v, want no provider error text: no lane started", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != "outside" {
		t.Fatalf("cause = %q, want outside", got)
	}
	if len(bl.launched) != 0 {
		t.Fatalf("launched = %v, want no reviewer", bl.launched)
	}
}

func TestNoLaneStartedNamesNotPicked(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	e.project.Models = map[string]config.ModelOverride{"m-b": {MaxChangedLines: 100}}
	e.git.changedLines = 512
	at, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err == nil {
		t.Fatal("Run succeeded; want a stop with no lane started")
	}
	want := "no reviewer lane started: alpha/m-a skipped by the provider block of " + blockAt(at) +
		" (usage_limit_reached); not picked: beta/m-b (changed-line cap or not_during); " +
		"no split: no changed file matches the test globs; worktree kept"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want %q", err, want)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(bl.launched) != 0 {
		t.Fatalf("launched = %v, want no reviewer", bl.launched)
	}
}
