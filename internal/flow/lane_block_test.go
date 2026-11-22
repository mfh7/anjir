package flow

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// laneD is the fourth lane of the duplicate skip test.
var laneD = Lane{Harness: "delta", Model: "m-d", Effort: "low", Actor: "act-d"}

// seedLaneBlock records a provider block of a lane on a task of its own, as an
// earlier run of the flow would, and returns when that run ended and its task.
func seedLaneBlock(t *testing.T, e env, lane Lane, label string) (time.Time, string) {
	t.Helper()
	task, err := e.led.NewTask("lane", "one-shot", "t/lane-block")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	seedRun(t, e, task, "code-reviewer", lane, "stopped", "provider blocked: "+label)
	return lastRunEnd(t, e, task), task
}

// seedDoneRun records a done run of a lane on a task of its own, as a writer
// that worked on the lane would leave behind.
func seedDoneRun(t *testing.T, e env, lane Lane) {
	t.Helper()
	task, err := e.led.NewTask("lane", "one-shot", "t/lane-done")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	seedRun(t, e, task, "code-writer", lane, "done", "")
}

// seedRun starts and ends one run of a lane on a task.
func seedRun(t *testing.T, e env, task, role string, lane Lane, status, reason string) {
	t.Helper()
	id, err := e.led.StartRun(task, role, lane.Harness, lane.Model, "pane-9", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := e.led.EndRun(id, status, reason); err != nil {
		t.Fatalf("EndRun: %v", err)
	}
}

// lastRunEnd is the ended_at of a task's last run, parsed as the flow's own
// ledger read parses it.
func lastRunEnd(t *testing.T, e env, task string) time.Time {
	t.Helper()
	runs, err := e.led.Runs(task)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}
	at, err := time.Parse(time.RFC3339Nano, runs[len(runs)-1].EndedAt.String)
	if err != nil {
		t.Fatalf("parse ended_at: %v", err)
	}
	return at
}

// blockAt renders a block time as the skip line does.
func blockAt(at time.Time) string {
	return at.UTC().Format(time.RFC3339)
}

// stubLaneBlock replaces the block read of one lane with a fixed answer; a test
// uses it for a block older than the TTL, which the ledger would have to sit
// out.
func stubLaneBlock(t *testing.T, lane Lane, at time.Time) {
	t.Helper()
	old := lastLaneBlock
	lastLaneBlock = func(_ *ledger.Ledger, harness, model string) (time.Time, string, bool, error) {
		if harness != lane.Harness || model != lane.Model {
			return time.Time{}, "", false, nil
		}
		return at, "usage_limit_reached", true, nil
	}
	t.Cleanup(func() { lastLaneBlock = old })
}

// withDelta adds the fourth lane's harness to the table.
func withDelta(e *env) {
	e.deps.Harnesses["delta"] = harness.Harness{
		Name:       "delta",
		Cmd:        "delta-agent",
		ModelArgs:  []string{"--model", "{model}"},
		EffortArgs: []string{"--effort", "{effort}"},
		PromptArgs: []string{"--prompt", "{prompt}"},
	}
}

func TestLaneSkipPrimaryWithinTTL(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	at, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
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
	if got := eventLines(t, e.led, id, "cause"); len(got) != 0 {
		t.Fatalf("cause events = %q, want none", got)
	}
	cp, ok, err := lastCheckpoint(e.led, id)
	if err != nil || !ok {
		t.Fatalf("lastCheckpoint = %v, %v", ok, err)
	}
	if cp.Stage != "reviewed" || cp.Harness != "beta" || cp.Model != "m-b" {
		t.Fatalf("checkpoint = %+v, want reviewed on beta/m-b", cp)
	}
}

func TestLaneSkipRetriedAfterTTL(t *testing.T) {
	t.Run("exactly the TTL", func(t *testing.T) {
		stubLaneBlock(t, laneA, time.Now().Add(-laneBlockTTL))
		bl := &blockLanes{}
		e := blockEnv(t, bl)

		id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if want := []string{"alpha/m-a"}; !slices.Equal(bl.launched, want) {
			t.Fatalf("launched = %v, want the lane tried again %v", bl.launched, want)
		}
		if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
			t.Fatalf("lane events = %q, want none", got)
		}
	})
	t.Run("inside the TTL", func(t *testing.T) {
		stubLaneBlock(t, laneA, time.Now().Add(-5*time.Hour-59*time.Minute))
		bl := &blockLanes{}
		e := blockEnv(t, bl)

		if _, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB)); err != nil {
			t.Fatalf("Run: %v", err)
		}
		if want := []string{"beta/m-b"}; !slices.Equal(bl.launched, want) {
			t.Fatalf("launched = %v, want the blocked lane skipped %v", bl.launched, want)
		}
	})
}

func TestLaneSkipClearedByLaterDone(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	seedLaneBlock(t, e, laneA, "usage_limit_reached")
	seedDoneRun(t, e, laneA)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the cleared lane %v", bl.launched, want)
	}
	if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
		t.Fatalf("lane events = %q, want none", got)
	}
}

func TestLaneSkipOtherModelKeepsLane(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	seedLaneBlock(t, e, Lane{Harness: "alpha", Model: "m-x"}, "usage_limit_reached")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the primary %v", bl.launched, want)
	}
	if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
		t.Fatalf("lane events = %q, want none", got)
	}
}

func TestLaneSkipAltInNextLane(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := blockEnv(t, bl)
	at, _ := seedLaneBlock(t, e, laneB, "usage_limit_reached")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB, laneC))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "gamma/m-c"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the blocked alternative skipped %v", bl.launched, want)
	}
	want := []string{
		"lane review beta/m-b skipped: provider blocked at " + blockAt(at) + " (usage_limit_reached)",
		"lane review alpha/m-a -> gamma/m-c: provider blocked (usage_limit_reached)",
	}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want %q", got, want)
	}
}

func TestLaneSkipAltInCapPick(t *testing.T) {
	t.Run("the pick skips the blocked lane", func(t *testing.T) {
		bl := &blockLanes{}
		e := blockEnv(t, bl)
		e.project.Models = map[string]config.ModelOverride{"m-a": {MaxChangedLines: 100}}
		e.git.changedLines = 512
		at, _ := seedLaneBlock(t, e, laneB, "usage_limit_reached")

		id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB, laneC))
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if want := []string{"gamma/m-c"}; !slices.Equal(bl.launched, want) {
			t.Fatalf("launched = %v, want %v", bl.launched, want)
		}
		want := []string{
			"lane review beta/m-b skipped: provider blocked at " + blockAt(at) + " (usage_limit_reached)",
			"lane review alpha/m-a -> gamma/m-c: 512 changed lines over cap 100",
		}
		if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
			t.Fatalf("lane events = %q, want %q", got, want)
		}
	})
	t.Run("no lane fits names the skipped ones", func(t *testing.T) {
		bl := &blockLanes{}
		e := blockEnv(t, bl)
		e.project.Models = map[string]config.ModelOverride{"m-a": {MaxChangedLines: 100}}
		e.git.changedLines = 512
		seedLaneBlock(t, e, laneB, "usage_limit_reached")
		seedLaneBlock(t, e, laneC, "usage_limit_reached")

		id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB, laneC))
		if err == nil {
			t.Fatal("Run succeeded; want a stop with no lane that fits")
		}
		want := "no reviewer lane fits 512 changed lines (caps: m-a=100); skipped: beta/m-b, gamma/m-c"
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want %q", err, want)
		}
		wantStatus(t, e.led, id, "stopped")
		if len(bl.launched) != 0 {
			t.Fatalf("launched = %v, want no reviewer", bl.launched)
		}
	})
}

func TestLaneSkipNoDuplicateSkipLine(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"gamma": true}}
	e := blockEnv(t, bl)
	withDelta(&e)
	e.project.Models = map[string]config.ModelOverride{"m-a": {MaxChangedLines: 100}}
	e.git.changedLines = 512
	at, _ := seedLaneBlock(t, e, laneB, "usage_limit_reached")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB, laneC, laneD))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"gamma/m-c", "delta/m-d"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want %v", bl.launched, want)
	}
	want := []string{
		"lane review beta/m-b skipped: provider blocked at " + blockAt(at) + " (usage_limit_reached)",
		"lane review alpha/m-a -> gamma/m-c: 512 changed lines over cap 100",
		"lane review gamma/m-c -> delta/m-d: provider blocked (usage_limit_reached)",
	}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want one skip line for beta %q", got, want)
	}
}

// A round that starts on a stored alternative, as a continued task does after
// keepReviewLane kept the lane that reviewed, skips that lane once and not
// twice: the skip line of the primary branch and the range scan are one line.
func TestLaneSkipStoredAltNoDuplicateSkipLine(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	at, _ := seedLaneBlock(t, e, laneB, "usage_limit_reached")
	r := blockReq(laneB, laneC)
	r.Reviewer, r.ReviewerActor = laneB, laneB.Actor
	id, _ := seedStopped(t, e, r)
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"gamma/m-c"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want only the next lane %v", bl.launched, want)
	}
	want := []string{
		"lane review beta/m-b skipped: provider blocked at " + blockAt(at) + " (usage_limit_reached)",
		"lane review beta/m-b -> gamma/m-c: provider blocked (usage_limit_reached)",
	}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want one skip line for beta %q", got, want)
	}
}

func TestLaneSkipNothingLeft(t *testing.T) {
	t.Run("every lane blocked before the round", func(t *testing.T) {
		bl := &blockLanes{}
		e := blockEnv(t, bl)
		atA, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")
		atB, _ := seedLaneBlock(t, e, laneB, "usage_limit_reached")

		id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
		if err == nil {
			t.Fatal("Run succeeded; want a stop with no lane left")
		}
		want := "no reviewer lane started: alpha/m-a skipped by the provider block of " + blockAt(atA) +
			" (usage_limit_reached), beta/m-b skipped by the provider block of " + blockAt(atB) +
			" (usage_limit_reached); worktree kept"
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want %q", err, want)
		}
		wantStatus(t, e.led, id, "stopped")
		if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != "outside" {
			t.Fatalf("cause = %q, want outside", got)
		}
		if len(bl.launched) != 0 {
			t.Fatalf("launched = %v, want no reviewer", bl.launched)
		}
	})
	t.Run("a skipped alternative and no lane left", func(t *testing.T) {
		bl := &blockLanes{blocked: map[string]bool{"alpha": true, "gamma": true}}
		e := blockEnv(t, bl)
		seedLaneBlock(t, e, laneB, "usage_limit_reached")

		id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB, laneC))
		if err == nil {
			t.Fatal("Run succeeded; want a stop with no lane left")
		}
		want := "provider error: usage_limit_reached; no reviewer lane left (tried: alpha/m-a, gamma/m-c); worktree kept; skipped: beta/m-b"
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want %q", err, want)
		}
		wantStatus(t, e.led, id, "stopped")
		if want := []string{"alpha/m-a", "gamma/m-c"}; !slices.Equal(bl.launched, want) {
			t.Fatalf("launched = %v, want %v", bl.launched, want)
		}
	})
}

func TestLaneSkipReadErrorFailsOpen(t *testing.T) {
	notices := quietNotice(t)
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	old := lastLaneBlock
	lastLaneBlock = func(*ledger.Ledger, string, string) (time.Time, string, bool, error) {
		return time.Time{}, "", false, errors.New("boom")
	}
	t.Cleanup(func() { lastLaneBlock = old })

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the primary %v", bl.launched, want)
	}
	if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
		t.Fatalf("lane events = %q, want none", got)
	}
	want := []string{fmt.Sprintf("anjir2: read the provider blocks of the reviewer lanes of %s: boom; no lane is skipped", id)}
	if !slices.Equal(*notices, want) {
		t.Fatalf("notices = %q, want %q", *notices, want)
	}
}

func TestLaneSkipBriefRound(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	at, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")
	r := briefReq()
	r.BriefReviewer = laneA
	r.ReviewerAlts = []Lane{laneB}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the brief on %v", bl.launched, want)
	}
	want := []string{
		"lane brief alpha/m-a skipped: provider blocked at " + blockAt(at) + " (usage_limit_reached)",
		"lane brief alpha/m-a -> beta/m-b: provider blocked (usage_limit_reached)",
	}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want %q", got, want)
	}
}
