package flow

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// piError sets the newest record to a pi provider error with its own time.
func (r *apiRig) piError(id string, status int, code string, transient bool, at time.Time) {
	tr := transient
	r.rec, r.isErr = APIRecord{ID: id, Status: status, Code: code, Transient: &tr, At: at}, true
}

func TestGuardPiTransientPromptsAfterGrace(t *testing.T) {
	r := newAPIRig(t)
	r.w.harness = "pi"
	r.piError("e1", 429, "free_quota_rpm", true, r.clk.now)
	r.ok(0) // the episode starts at the record's time
	r.wantNotes("watchdog: api error: free_quota_rpm")
	r.ok(20 * time.Second)
	r.wantActions(0, 0)
	r.ok(10 * time.Second) // 30 s after the record: one prompt
	r.wantActions(1, 1)
	if r.st.stalls != 1 {
		t.Fatalf("stalls = %d, want 1", r.st.stalls)
	}
}

func TestGuardPiRetryUnderWayWaits(t *testing.T) {
	// The pane is busy: the agent is retrying, so the guard does nothing.
	r := newAPIRig(t)
	r.w.harness = "pi"
	r.e.herdr.status = "working"
	r.piError("e1", 503, "", true, r.clk.now)
	r.ok(30 * time.Second)
	r.wantNotes()
	r.wantActions(0, 0)

	// A newer error record inside the grace starts a new episode.
	r = newAPIRig(t)
	r.w.harness = "pi"
	r.piError("e1", 503, "", true, r.clk.now)
	r.ok(0)
	r.piError("e2", 503, "", true, r.clk.now.Add(10*time.Second))
	r.ok(10 * time.Second)
	r.ok(10 * time.Second) // 10 s into the new grace
	r.wantActions(0, 0)
}

func TestGuardPiNonTransientStopsOutside(t *testing.T) {
	r := newAPIRig(t)
	r.w.harness = "pi"
	r.piError("e1", 429, "1308", false, r.clk.now)
	r.ok(0) // the episode starts and holds the stall clock
	r.wantNotes()
	r.ok(20 * time.Second)
	r.wantActions(0, 0)
	_, _, err := r.tick(10 * time.Second)
	if !isOutside(err) || stopCause(err) != causeOutside {
		t.Fatalf("err = %v, want an outside stop", err)
	}
	if !strings.Contains(err.Error(), "provider error: 1308; worktree kept") {
		t.Fatalf("err = %v", err)
	}
	r.wantNotes("api-block: api error: 1308")
	r.wantActions(0, 0)
}

func TestGuardSecondAPIErrorSameWaitStops(t *testing.T) {
	r := newAPIRig(t)
	r.w.harness = "pi"
	r.piError("e1", 503, "", true, r.clk.now)
	r.ok(0)
	r.ok(30 * time.Second) // the first prompt
	r.wantActions(1, 1)
	r.piError("e2", 503, "", true, r.clk.now.Add(time.Second))
	r.ok(time.Second) // a new episode starts
	_, _, err := r.tick(30 * time.Second)
	var se stallError
	if !errors.As(err, &se) {
		t.Fatalf("err = %v, want a stallError", err)
	}
	if got := r.notes[len(r.notes)-1]; got != "watchdog: stalled twice: stopping" {
		t.Fatalf("last note = %q", got)
	}
	r.wantActions(1, 1)
}

func TestGuardAPIGraceFromRecordTime(t *testing.T) {
	r := newAPIRig(t)
	r.w.harness = "pi"
	r.piError("e1", 503, "", true, r.clk.now.Add(-5*time.Minute))
	r.ok(time.Second) // the record is old: the grace is already over
	r.wantActions(1, 1)
}

func TestGuardAPIGraceZeroRecordTimeUsesFirstTick(t *testing.T) {
	r := newAPIRig(t)
	r.w.harness = "pi"
	r.piError("e1", 503, "", true, time.Time{})
	r.ok(0) // the first tick starts the grace
	r.ok(20 * time.Second)
	r.wantActions(0, 0)
	r.ok(10 * time.Second)
	r.wantActions(1, 1)
}
