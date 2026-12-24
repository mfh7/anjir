package flow

import (
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// addRun records a finished run of role on task id.
func addRun(t *testing.T, e env, id, role, status string) {
	t.Helper()
	runID, err := e.led.StartRun(id, role, "other", "model-x", "pane-x", "")
	if err != nil {
		t.Fatalf("StartRun(%s): %v", role, err)
	}
	if err := e.led.EndRun(runID, status, ""); err != nil {
		t.Fatalf("EndRun(%s): %v", role, err)
	}
}

func TestContinueRechecksCorrectedBrief(t *testing.T) {
	t.Run("outside stop rechecks", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		r := correctedReq()
		id, _ := seedStopped(t, e, r)
		addDoneBriefRun(t, e, id)

		var reviewPrompts []string
		route := routeRuns(e, e.workerReports("did the thing"), okVerdict)
		e.herdr.onRun = func(dir string, argv []string) {
			prompt := launchPrompt(argv)
			if strings.Contains(prompt, reviewerMarker) {
				reviewPrompts = append(reviewPrompts, prompt)
			}
			route(dir, argv)
		}

		line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
		if err != nil {
			t.Fatalf("Continue: %v", err)
		}
		if !strings.Contains(line, "brief after an outside stop") {
			t.Fatalf("continue line = %q, want the brief stage", line)
		}
		wantStatus(t, e.led, id, "done")
		if len(reviewPrompts) != 1 {
			t.Fatalf("brief reviewer launches = %d, want exactly one check", len(reviewPrompts))
		}
		for _, path := range []string{
			scratchBriefPath(e, id, briefBeforeFile),
			scratchBriefPath(e, id, briefFindingsFile),
		} {
			if !strings.Contains(reviewPrompts[0], path) {
				t.Errorf("rerun brief prompt lacks scratch path %q:\n%s", path, reviewPrompts[0])
			}
		}
	})
	t.Run("brief gaps stop refused", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)

		id, err := Run(context.Background(), e.deps, e.repo, e.project, correctedReq())
		if err == nil {
			t.Fatal("Run: want a blocking corrected brief to stop the task")
		}
		wantStatus(t, e.led, id, "stopped")
		if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != causeBrief {
			t.Fatalf("cause = %q, want %q", got, causeBrief)
		}
		continueRefusal(t, e, id, "not an outside cause (cause: brief)")
	})
}

func TestContinueWriterAfterCorrectedBrief(t *testing.T) {
	runs := []ledger.Run{
		{ID: 1, Role: briefSeat, Status: "done"},
		{ID: 2, Role: briefWriterSeat, Status: "done"},
		{ID: 3, Role: briefSeat, Status: "done"},
		{ID: 4, Role: "code-writer", Status: "done"},
	}
	t.Run("plan", func(t *testing.T) {
		in, _ := planInputBase(t, TierOneShot)
		in.Request.Seat = "code-writer"
		in.Runs = runs
		plan := PlanContinue(in)
		if plan.Reason != "" || plan.Next != NextWriter {
			t.Fatalf("plan = %+v, want %q", plan, NextWriter)
		}
	})
	t.Run("no second brief round", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		r := correctedReq()
		r.Seat = "code-writer"
		id, _ := seedStopped(t, e, r)
		for _, run := range []struct{ role, status string }{
			{briefSeat, "done"},
			{briefWriterSeat, "done"},
			{briefSeat, "done"},
			{"code-writer", "done"},
		} {
			addRun(t, e, id, run.role, run.status)
		}
		if err := e.led.AddEvent(id, "verdict", "brief: OK"); err != nil {
			t.Fatal(err)
		}
		var reviewLaunches int
		route := routeRuns(e, e.workerReports("did the thing"), okVerdict)
		e.herdr.onRun = func(dir string, argv []string) {
			if strings.Contains(launchPrompt(argv), reviewerMarker) {
				reviewLaunches++
			}
			route(dir, argv)
		}

		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if reviewLaunches != 0 {
			t.Fatalf("brief reviewer launches = %d, want no second brief round", reviewLaunches)
		}
		got, err := e.led.Runs(id)
		if err != nil {
			t.Fatal(err)
		}
		briefRuns := 0
		for _, run := range got {
			if run.Role == briefSeat {
				briefRuns++
			}
		}
		if briefRuns != 2 {
			t.Fatalf("brief-reviewer runs = %d, want the two recorded before and none new", briefRuns)
		}
	})
}
