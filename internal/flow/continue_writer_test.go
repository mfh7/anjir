package flow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	writerLeftCommit = "the writer left a commit with no checkpoint; continue cannot pick that up yet"
	writerNoPickup   = "stopped inside the writer stage; continue cannot pick that up yet"
)

// writerStopInput is a stopped task whose brief passed and whose writer run
// ended with no checkpoint.
func writerStopInput(t *testing.T) ContinueInput {
	t.Helper()
	in, _ := planInputBase(t, TierOneShot)
	in.Request.Seat = "code-writer"
	in.TipOnBase = true
	in.Runs = []ledger.Run{
		{ID: 1, Role: briefSeat, Status: "done"},
		{ID: 2, Role: "code-writer", Status: "done"},
	}
	return in
}

func TestPlanContinueWriterNoCommitRunsWriter(t *testing.T) {
	plan := PlanContinue(writerStopInput(t))
	if plan.Reason != "" || plan.Next != NextWriter || plan.Stage != "" {
		t.Fatalf("plan = %+v, want the writer with no stage", plan)
	}
}

func TestPlanContinueWriterLeftCommitRefused(t *testing.T) {
	in := writerStopInput(t)
	in.TipOnBase = false
	if plan := PlanContinue(in); plan.Reason != writerLeftCommit {
		t.Fatalf("reason = %q, want %q", plan.Reason, writerLeftCommit)
	}
}

func TestPlanContinueWriterDirtyStillRefused(t *testing.T) {
	in := writerStopInput(t)
	in.WorktreeClean = false
	if plan := PlanContinue(in); !strings.Contains(plan.Reason, "is not clean") {
		t.Fatalf("reason = %q, want the not-clean refusal", plan.Reason)
	}
}

func TestPlanContinueOtherSeatRunRefused(t *testing.T) {
	in := writerStopInput(t)
	in.Runs = append(in.Runs, ledger.Run{ID: 3, Role: "code-reviewer", Status: "done"})
	if plan := PlanContinue(in); plan.Reason != writerNoPickup {
		t.Fatalf("reason = %q, want %q", plan.Reason, writerNoPickup)
	}
}

// seedWriterStop leaves a stopped task with a done brief round and a done
// writer run, no checkpoint.
func seedWriterStop(t *testing.T, e env) string {
	t.Helper()
	id, _ := seedStopped(t, e, briefReq())
	addDoneBriefRun(t, e, id)
	if err := e.led.AddEvent(id, "verdict", "brief: gaps of T-1 answered"); err != nil {
		t.Fatal(err)
	}
	runID, err := e.led.StartRun(id, "code-writer", "fake", "model-a", "pane-0", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.led.EndRun(runID, "done", ""); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestContinueWriterRerunSkipsBrief(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id := seedWriterStop(t, e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 3 || runs[0].Role != briefSeat || runs[1].Role != "code-writer" || runs[2].Role != "code-writer" {
		t.Fatalf("runs = %+v, want the old brief and writer, then one new writer", runs)
	}
	if e.herdr.runs != 1 {
		t.Fatalf("launches = %d, want only the writer", e.herdr.runs)
	}
	want := "continue: at writer after an outside stop (1 of 3)"
	found := false
	for _, line := range dispatchLines(t, e.led, id) {
		found = found || line == want
	}
	if !found {
		t.Fatalf("dispatch lines = %q, want %q", dispatchLines(t, e.led, id), want)
	}
}

func TestContinueWriterRerunReviewerOverride(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id := seedWriterStop(t, e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{Reviewer: laneOverride, Decision: "D-1"})
	if err != nil {
		t.Fatalf("ContinueWith: %v", err)
	}
	want := "lane: reviewer"
	found := false
	for _, line := range dispatchLines(t, e.led, id) {
		found = found || (strings.HasPrefix(line, want) && strings.HasSuffix(line, "by D-1"))
	}
	if !found {
		t.Fatalf("dispatch lines = %q, want a lane line", dispatchLines(t, e.led, id))
	}
}

func TestContinueTipOnBaseMergeBaseError(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id := seedWriterStop(t, e)
	e.git.mergeBaseFn = func(string, string) (string, error) { return "", errors.New("no merge base") }

	continueRefusal(t, e, id, writerLeftCommit)
	if got := dispatchLines(t, e.led, id); len(got) != 0 {
		t.Fatalf("dispatch lines = %q, want none: no claim taken", got)
	}
	wantStatus(t, e.led, id, "stopped")
}
