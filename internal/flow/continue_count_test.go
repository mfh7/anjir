package flow

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// countEvents builds the event list of a continue round: the dispatch at t0 and
// the stop that followed it at t1.
func countEvents(kind, line, t1 string) []ledger.Event {
	return []ledger.Event{
		{ID: 1, Kind: "dispatch", Time: "2026-01-01T10:00:00Z", Line: "continue: at review after an outside stop (1 of 3)"},
		{ID: 2, Kind: kind, Time: t1, Line: line},
	}
}

const noLaneStartedLine = noLaneStartedPrefix + "alpha/m-a skipped by the provider block of 2026-01-01T09:00:00Z (usage_limit_reached); worktree kept"

func TestUncountedContinueNoAgent(t *testing.T) {
	events := countEvents("escalate", noLaneStartedLine, "2026-01-01T10:00:01Z")
	if got := uncountedContinues(events, nil); got != 1 {
		t.Fatalf("uncountedContinues = %d, want 1", got)
	}
}

func TestUncountedContinueAgentStarted(t *testing.T) {
	events := countEvents("escalate", noLaneStartedLine, "2026-01-01T10:00:01Z")
	runs := []ledger.Run{{StartedAt: "2026-01-01T10:00:00.500000000Z", Origin: ledger.OriginFlow}}
	if got := uncountedContinues(events, runs); got != 0 {
		t.Fatalf("uncountedContinues = %d, want 0: a flow run started", got)
	}
}

func TestUncountedContinueOtherStop(t *testing.T) {
	events := countEvents("escalate", "provider error: usage_limit_reached; worktree kept", "2026-01-01T10:00:01Z")
	if got := uncountedContinues(events, nil); got != 0 {
		t.Fatalf("uncountedContinues = %d, want 0: another stop", got)
	}
}

func TestUncountedContinueHandRunIgnored(t *testing.T) {
	events := countEvents("escalate", noLaneStartedLine, "2026-01-01T10:00:01Z")
	runs := []ledger.Run{{StartedAt: "2026-01-01T10:00:00.500000000Z", Origin: ledger.OriginHand}}
	if got := uncountedContinues(events, runs); got != 1 {
		t.Fatalf("uncountedContinues = %d, want 1: a hand run is not the continue's", got)
	}
}

// TestContinueAfterNoLaneStartedNotRefused: a continue that started no agent
// does not count against the limit, so the fourth continue line still reads
// "(3 of 3)" and the continue is not refused.
func TestContinueAfterNoLaneStartedNotRefused(t *testing.T) {
	e := newEnv(t)
	id := seedTestedReviewed(t, &e)
	for i := 1; i <= 3; i++ {
		if err := e.led.AddEvent(id, "dispatch", fmt.Sprintf("continue: at review after an outside stop (%d of 3)", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.led.AddEvent(id, "escalate", noLaneStartedLine); err != nil {
		t.Fatal(err)
	}
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	if _, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{}); err != nil {
		t.Fatalf("ContinueWith: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	var found bool
	for _, line := range dispatchLines(t, e.led, id) {
		found = found || strings.HasSuffix(line, "(3 of 3)")
	}
	if !found {
		t.Fatalf("dispatch events = %q, want a continue line reading (3 of 3)", dispatchLines(t, e.led, id))
	}
}
