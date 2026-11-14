package flow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// runsAt returns the run rows of a task; the assertion helpers below use it.
func runsAt(t *testing.T, e env, id string) []runRow {
	t.Helper()
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}
	out := make([]runRow, len(runs))
	for i, r := range runs {
		out[i] = runRow{role: r.Role, status: r.Status, started: r.StartedAt, ended: r.EndedAt.String, endedOK: r.EndedAt.Valid}
	}
	return out
}

// runRow is the part of a ledger run these tests check.
type runRow struct {
	role, status, started, ended string
	endedOK                      bool
}

// TestWriterRunEndsWhenItsReportIsConsumed: the writer's run is done and
// ended while the flow still has tests, review and land ahead of it, so the
// watchdog never sees a finished writer as a running run.
func TestWriterRunEndsWhenItsReportIsConsumed(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did the thing")
	var atLand []runRow
	e.git.onLand = func() { atLand = runsAt(t, e, "T-1") }

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(atLand) != 1 || atLand[0].status != "done" || !atLand[0].endedOK {
		t.Fatalf("runs at land = %+v, want the writer run already done and ended", atLand)
	}
	runs := runsAt(t, e, id)
	if len(runs) != 1 || runs[0].status != "done" || !runs[0].endedOK {
		t.Fatalf("runs = %+v, want one done run with an ended time", runs)
	}
}

// TestReviewerRunEndsWhenItsVerdictIsConsumed: the reviewer's run is done and
// ended before the task lands, so the verdict, not the land, ends it.
func TestReviewerRunEndsWhenItsVerdictIsConsumed(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), "looks right\nVERDICT: OK", verifyOK, &n)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	task, err := e.led.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if !task.FinishedAt.Valid {
		t.Fatal("task has no finished time")
	}
	runs := runsAt(t, e, id)
	if len(runs) != 2 {
		t.Fatalf("runs = %+v, want the writer and the reviewer", runs)
	}
	for i, run := range runs {
		if run.status != "done" || !run.endedOK {
			t.Fatalf("run %d = %+v, want done with an ended time", i, run)
		}
	}
	if runs[1].role != seatReviewer {
		t.Fatalf("second run role = %q, want the reviewer", runs[1].role)
	}
	if runs[1].ended > task.FinishedAt.String {
		t.Fatalf("reviewer run ended at %q, after the land at %q", runs[1].ended, task.FinishedAt.String)
	}
}

// TestStopRoundStartsANewWriterRun: the one fix round after a failing test is
// a NEW code-writer run on the same pane and lane, and the fix report ends it.
func TestStopRoundStartsANewWriterRun(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("tried")
	calls := 0
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		calls++
		if calls == 1 {
			return "FAIL: boom", errors.New("exit status 1")
		}
		return "ok", nil
	}
	e.herdr.onPrompt = e.workerReportsAgain("fixed")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake", WriterActor: "Opick"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs := runsAt(t, e, id)
	if len(runs) != 2 {
		t.Fatalf("runs = %+v, want the writer run and the fix run", runs)
	}
	writer, fix := runs[0], runs[1]
	if writer.role != seatWriter || fix.role != seatWriter {
		t.Fatalf("roles = %q, %q; want both code-writer", writer.role, fix.role)
	}
	for i, run := range runs {
		if run.status != "done" || !run.endedOK {
			t.Fatalf("run %d = %+v, want done with an ended time", i, run)
		}
	}
	if fix.started < writer.ended {
		t.Fatalf("fix run started %q, before the writer ended %q", fix.started, writer.ended)
	}
	rows, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if rows[1].Pane != rows[0].Pane || rows[1].Harness != rows[0].Harness || rows[1].Model != rows[0].Model {
		t.Fatalf("fix run = %+v, want the writer's pane, harness and model", rows[1])
	}
	if !rows[1].Actor.Valid || rows[1].Actor.String != "Opick" {
		t.Fatalf("fix run actor = %v, want the writer's actor", rows[1].Actor)
	}
}

// TestStoppedTaskLeavesNoRunningRun: a stop during the report wait ends the
// open writer run with the exit reason, and nothing stays running.
func TestStoppedTaskLeavesNoRunningRun(t *testing.T) {
	e := newEnv(t)
	e.deps.WorkerTimeout = 30 * time.Millisecond
	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil {
		t.Fatal("Run: want a timeout")
	}
	wantNoRunningRun(t, e, id)
	runs := runsAt(t, e, id)
	if len(runs) != 1 || runs[0].status != "stopped" || !runs[0].endedOK {
		t.Fatalf("runs = %+v, want one stopped run with an ended time", runs)
	}
}

// TestCancelledTaskLeavesNoRunningRun: a cancel during the report wait ends
// the open run as stopped and leaves nothing running.
func TestCancelledTaskLeavesNoRunningRun(t *testing.T) {
	e := newEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	e.herdr.onRun = func(string, []string) { cancel() }
	id, err := Run(ctx, e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil {
		t.Fatal("Run: want a cancel error")
	}
	if !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("Run error = %v, want the cancel reason", err)
	}
	wantNoRunningRun(t, e, id)
}

// wantNoRunningRun fails when the ledger still records a running run.
func wantNoRunningRun(t *testing.T, e env, id string) {
	t.Helper()
	runs, err := e.led.RunningRuns()
	if err != nil {
		t.Fatalf("RunningRuns: %v", err)
	}
	for _, run := range runs {
		if run.Task == id {
			t.Fatalf("run %d of %s is still running", run.ID, id)
		}
	}
}
