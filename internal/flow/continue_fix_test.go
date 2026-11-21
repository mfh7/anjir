package flow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/report"
)

// TestContinueClaimUsesPlanningPID: a winner that claims the task while this
// client plans is not replaced, because the claim compares the planning pid.
func TestContinueClaimUsesPlanningPID(t *testing.T) {
	e := newEnv(t)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	e.deps.PID = func() int { return 111 }
	// The first Head call is the plan's tip read: a concurrent winner claims
	// the task there, after this client read the stored pid.
	e.git.headFn = func(n int) string {
		if n == 1 {
			if err := e.led.SetClientPID(id, 222); err != nil {
				t.Fatalf("SetClientPID: %v", err)
			}
		}
		return "sha-1"
	}

	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil || !strings.Contains(err.Error(), "another client took the task") {
		t.Fatalf("Continue error = %v, want the lost claim", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 || e.herdr.panes != 0 {
		t.Fatalf("landed = %v, panes = %d; want no work", e.git.landed, e.herdr.panes)
	}
}

// TestContinueReviewBlockingOpensWriterPane: a fresh review at a continue has
// no writer pane, so a blocking verdict opens a new writer session instead of
// prompting an empty pane.
func TestContinueReviewBlockingOpensWriterPane(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("fixed it"), blockVerdict, verifyOK, &n)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if n.review != 1 || n.verify != 1 {
		t.Fatalf("review launches = %+v, want one review and one verification", n)
	}
	if len(e.herdr.prompts) != 0 {
		t.Fatalf("prompts = %d, want the fix launched as a new session", len(e.herdr.prompts))
	}
	if e.herdr.panes != 3 {
		t.Fatalf("panes = %d, want the review, the new writer and the verification", e.herdr.panes)
	}
	found := false
	for _, argv := range e.herdr.argvs {
		prompt := argv[len(argv)-1]
		if strings.Contains(prompt, continueFixNote) {
			found = true
			if !strings.Contains(prompt, "parse drops the last byte") {
				t.Fatalf("the fix session prompt lacks the findings")
			}
		}
	}
	if !found {
		t.Fatal("no new writer session carried the continue fix note")
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}

// TestContinueVerifyStopKeepsFixedBoundary: a verification that fails outside
// leaves the "fixed" checkpoint as the last boundary, so the next continue
// still plans the verification.
func TestContinueVerifyStopKeepsFixedBoundary(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	reportID := addVerdict(t, e, id, "VERDICT: blocking: parse drops the last byte")
	addCheckpoint(t, e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", ReportID: reportID, Harness: "other", Model: "rev-model"})
	addCheckpoint(t, e, id, checkpoint{Stage: "fixed", SHA: "sha-1", Harness: "fake", FixUsed: true})
	if err := report.Write(e.reportDir, id, "reviewer", blockVerdict); err != nil {
		t.Fatalf("write findings: %v", err)
	}
	e.herdr.runErr = errors.New("reviewer launch failed")

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err == nil {
		t.Fatal("Continue: want the reviewer launch failure")
	}
	cps := checkpoints(t, e.led, id)
	if last := cps[len(cps)-1]; last.Stage != "fixed" {
		t.Fatalf("last checkpoint = %q, want fixed", last.Stage)
	}
	wantStatus(t, e.led, id, "stopped")

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, true)
	if err != nil {
		t.Fatalf("Continue dry run: %v", err)
	}
	if !strings.Contains(line, "verify after the fixed checkpoint") {
		t.Fatalf("plan line = %q, want the verification", line)
	}
}

// TestContinueSpentRoundNoSecondFix: after a completed review fix, a failing
// re-gate stops the task instead of granting another writer fix. The ledger
// holds the failure the fix answered and the fix writer run that started at
// or after it, so both fix rounds read as used.
func TestContinueSpentRoundNoSecondFix(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	if err := e.led.AddEvent(id, "test", "fail: go test ./..."); err != nil {
		t.Fatalf("AddEvent test: %v", err)
	}
	fixRunID, err := e.led.StartRun(id, "code-writer", "fake", "model-a", "pane-0", "")
	if err != nil {
		t.Fatalf("StartRun fix writer: %v", err)
	}
	if err := e.led.EndRun(fixRunID, "done", ""); err != nil {
		t.Fatalf("EndRun fix writer: %v", err)
	}
	reportID := addVerdict(t, e, id, "VERDICT: blocking: parse drops the last byte")
	addCheckpoint(t, e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", ReportID: reportID, Harness: "other", Model: "rev-model"})
	addCheckpoint(t, e, id, checkpoint{Stage: "fixed", SHA: "sha-1", Harness: "fake", FixUsed: true})
	if err := report.Write(e.reportDir, id, "reviewer", blockVerdict); err != nil {
		t.Fatalf("write findings: %v", err)
	}
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		return "FAIL: boom", errors.New("exit 1")
	}

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err == nil {
		t.Fatal("Continue: want a stop on the failing test")
	}
	wantStatus(t, e.led, id, "stopped")
	if e.herdr.panes != 0 {
		t.Fatalf("panes = %d, want no second writer", e.herdr.panes)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want no landing", e.git.landed)
	}
}

// TestContinueGateFixedOneShotRunsTests: a gate-fixed one-shot re-runs the
// tests before the land, so a failing test stops it instead of landing. The
// ledger holds the failing test and the fix writer run that answered it, so
// the gate fix round reads as used.
func TestContinueGateFixedOneShotRunsTests(t *testing.T) {
	e := newEnv(t)
	id, _ := seedStopped(t, e, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	if err := e.led.AddEvent(id, "test", "fail: go test ./..."); err != nil {
		t.Fatalf("AddEvent test: %v", err)
	}
	fixRunID, err := e.led.StartRun(id, "code-writer", "fake", "model-a", "pane-0", "")
	if err != nil {
		t.Fatalf("StartRun fix writer: %v", err)
	}
	if err := e.led.EndRun(fixRunID, "done", ""); err != nil {
		t.Fatalf("EndRun fix writer: %v", err)
	}
	addCheckpoint(t, e, id, checkpoint{Stage: "fixed", SHA: "sha-1", Harness: "fake", FixUsed: true})
	calls := 0
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		calls++
		return "FAIL: boom", errors.New("exit 1")
	}

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err == nil {
		t.Fatal("Continue: want a stop on the failing test")
	}
	if calls == 0 {
		t.Fatal("the tests did not run again before the land")
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want no landing", e.git.landed)
	}
}
