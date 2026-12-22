package flow

import (
	"errors"
	"testing"
	"time"
)

func TestGuardBlockedPaneIsNotInterrupted(t *testing.T) {
	r := newAPIRig(t)
	r.e.herdr.status = "blocked"
	for i := 0; i < 4; i++ {
		r.ok(11 * time.Minute)
	}
	r.wantNotes()
	r.wantActions(0, 0)
	if r.st.stalls != 0 {
		t.Fatalf("stalls = %d, want 0", r.st.stalls)
	}
}

func TestGuardStallCountsAfterTheBlockEnds(t *testing.T) {
	r := newAPIRig(t)
	r.e.herdr.status = "blocked"
	r.ok(11 * time.Minute)
	r.e.herdr.status = "working"
	r.ok(9 * time.Minute)
	r.wantActions(0, 0)
	r.ok(2 * time.Minute)
	r.wantActions(1, 1)
}

func TestGuardUnreadablePaneStillStalls(t *testing.T) {
	r := newAPIRig(t)
	r.e.herdr.paneErr = errors.New("herdr down")
	r.ok(11 * time.Minute)
	r.wantActions(1, 1)
}

func TestGuardOddMarkOnABlockedPaneIsIgnored(t *testing.T) {
	r := newOddRig(t)
	r.clear()
	r.ok(time.Second)
	r.e.herdr.status = "blocked"
	r.set(6, "O3")
	r.ok(time.Second)
	r.wantActions(0, 0)
	r.e.herdr.status = "working"
	r.ok(time.Second)
	r.wantActions(0, 0)
	r.set(7, "O3")
	r.ok(time.Second)
	r.wantActions(1, 1)
}
