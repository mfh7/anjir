package flow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// keepEnv is an env whose Deps.KeepPanes is on: finished tasks leave their
// panes open for anjir2 clean.
func keepEnv(t *testing.T) env {
	t.Helper()
	e := newEnv(t)
	e.deps.KeepPanes = true
	return e
}

// noCloses asserts the fake closed nothing, so every pane of the task is
// still open.
func noCloses(t *testing.T, e env) {
	t.Helper()
	if len(e.herdr.closed) != 0 {
		t.Fatalf("closed panes = %v, want none with KeepPanes", e.herdr.closed)
	}
}

func TestKeepPanesLandedTaskKeepsPane(t *testing.T) {
	e := keepEnv(t)
	e.herdr.onRun = e.workerReports("did the thing")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	noCloses(t, e)
	if len(e.git.removed) != 1 {
		t.Fatalf("worktrees removed = %v, want the worktree gone as usual", e.git.removed)
	}
}

func TestKeepPanesStoppedTaskKeepsPane(t *testing.T) {
	e := keepEnv(t)
	e.herdr.onRun = e.workerReports("tried")
	e.deps.TestRunner = func(_ context.Context, _, _ string) (string, error) {
		return "nope", errors.New("exit status 1")
	}
	e.herdr.onPrompt = e.workerReportsAgain("tried again")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("Run error = %v, want stopped", err)
	}
	wantStatus(t, e.led, id, "stopped")
	noCloses(t, e)
}

func TestKeepPanesReviewedTaskKeepsBothPanes(t *testing.T) {
	e := keepEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if e.herdr.panes != 2 {
		t.Fatalf("panes issued = %d, want 2 (worker and reviewer)", e.herdr.panes)
	}
	noCloses(t, e)
}

func TestKeepPanesStalledTaskKeepsPane(t *testing.T) {
	e := keepEnv(t)
	// The activity is always old, so the guard stalls twice and stops the task.
	clk := &fakeClock{now: time.Now()}
	e.deps.Now = clk.Now
	e.deps.StallAfter = 20 * time.Millisecond
	e.deps.Activity = func(string, string) (time.Time, error) {
		clk.now = clk.now.Add(time.Millisecond)
		return time.Time{}, nil
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil {
		t.Fatal("Run succeeded; want the task stopped by a second stall")
	}
	wantStatus(t, e.led, id, "stopped")
	noCloses(t, e)
}

func TestKeepPanesRelaunchStillClosesReplacedPane(t *testing.T) {
	e := keepEnv(t)
	e.herdr.onRun = e.workerReports("did the thing")
	// The first start check finds no agent, so the pane is replaced by the
	// one relaunch; the second check sees the relaunched agent.
	e.herdr.waitFails = func(n int) error {
		if n == 1 {
			return errors.New("agent wait: no agent detected")
		}
		return nil
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	// Exactly one close: the dead pane the relaunch replaced. The pane the
	// task ended on stays open.
	if strings.Join(e.herdr.closed, ",") != "pane-1" {
		t.Fatalf("closed panes = %v, want only pane-1 (the replaced one)", e.herdr.closed)
	}
}

func TestDefaultStillClosesPanesOnStop(t *testing.T) {
	// The default (KeepPanes false) closes the pane of a stopped task, as
	// before this setting existed.
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("tried")
	e.deps.TestRunner = func(_ context.Context, _, _ string) (string, error) {
		return "nope", errors.New("exit status 1")
	}
	e.herdr.onPrompt = e.workerReportsAgain("tried again")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("Run error = %v, want stopped", err)
	}
	wantStatus(t, e.led, id, "stopped")
	closedPane(t, e.herdr, "pane-1")
}

// A reviewed task that went through a blocking review, a fix and the
// verification of the fix has three panes (worker, reviewer, verification
// reviewer); with KeepPanes none of them is closed.
func TestKeepPanesKeepsTheVerificationReviewerPaneToo(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.deps.KeepPanes = true
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if n.review != 1 || n.verify != 1 {
		t.Fatalf("reviewer launches = review %d, verify %d; want one each", n.review, n.verify)
	}
	noCloses(t, e)
}
