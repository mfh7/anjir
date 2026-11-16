package flow

import (
	"context"
	"testing"
)

// addDoneBriefRun records a brief-review run that ended done, as a stop
// outside the brief round leaves it.
func addDoneBriefRun(t *testing.T, e env, id string) {
	t.Helper()
	runID, err := e.led.StartRun(id, briefSeat, "other", "model-b", "pane-1", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := e.led.EndRun(runID, "done", ""); err != nil {
		t.Fatalf("EndRun: %v", err)
	}
}

// TestContinueBriefRoundSkipsDoneBrief: a recorded non-blocking brief verdict
// is not reviewed again, and a --brief-fixed answer is not claimed twice.
func TestContinueBriefRoundSkipsDoneBrief(t *testing.T) {
	t.Run("brief OK", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		id, _ := seedStopped(t, e, briefReq())
		addDoneBriefRun(t, e, id)
		if err := e.led.AddEvent(id, "verdict", "brief: OK"); err != nil {
			t.Fatal(err)
		}
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if e.herdr.panes != 1 || e.herdr.runs != 1 {
			t.Fatalf("panes = %d, launches = %d; want only the writer", e.herdr.panes, e.herdr.runs)
		}
		if got := eventLines(t, e.led, id, "verdict"); len(got) != 1 || got[0] != "brief: OK" {
			t.Fatalf("verdict events = %q, want the one recorded brief verdict", got)
		}
		runs, err := e.led.Runs(id)
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) != 2 || runs[0].Role != briefSeat || runs[1].Role != "code-writer" {
			t.Fatalf("runs = %+v, want the done brief then the writer", runs)
		}
	})
	t.Run("brief fixed answer", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		r := briefReq()
		r.BriefFixed = "T-0"
		id, _ := seedStopped(t, e, r)
		addDoneBriefRun(t, e, id)
		if err := e.led.AddEvent(id, "verdict", "brief: gaps of T-0 answered"); err != nil {
			t.Fatal(err)
		}
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if e.herdr.panes != 1 || e.herdr.runs != 1 {
			t.Fatalf("panes = %d, launches = %d; want only the writer and no second Claim", e.herdr.panes, e.herdr.runs)
		}
		if got := eventLines(t, e.led, id, "verdict"); len(got) != 1 || got[0] != "brief: gaps of T-0 answered" {
			t.Fatalf("verdict events = %q, want the recorded answer and no second brief", got)
		}
	})
}
