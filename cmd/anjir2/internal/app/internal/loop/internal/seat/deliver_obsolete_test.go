package seat

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// obsoletePrefix marks a queued text the drop tests treat as no longer worth
// typing.
func obsoletePrefix(text string) bool { return strings.HasPrefix(text, "stale") }

// TestQueueObsoleteHeadDroppedNextTypedSameTick: the stale head is marked
// delivered without being typed, and the row after it is typed in the same
// tick.
func TestQueueObsoleteHeadDroppedNextTypedSameTick(t *testing.T) {
	f := newQueueFixture()
	f.obs.WithQueueObsolete(obsoletePrefix)
	f.queue.add("p-manager", 1, "stale stop notice")
	f.queue.add("p-manager", 2, "live text")
	f.tick()
	if got := strings.Join(f.texts(), ","); got != "p-manager:live text" {
		t.Fatalf("delivered %q, want only the live text", got)
	}
	if fmt.Sprint(f.queue.marks) != "[1 2]" {
		t.Errorf("marks = %v, want the stale row and then the typed one", f.queue.marks)
	}
	if len(f.warnings) != 0 {
		t.Errorf("warnings = %v", f.warnings)
	}
	if f.rows.attempts != 0 {
		t.Errorf("a dropped row wrote %d ledger events, want none (D-96)", f.rows.attempts)
	}
}

// TestQueueObsoleteTwoDroppedThenLive: every stale row is marked and the first
// live row is typed.
func TestQueueObsoleteTwoDroppedThenLive(t *testing.T) {
	f := newQueueFixture()
	f.obs.WithQueueObsolete(obsoletePrefix)
	f.queue.add("p-manager", 1, "stale one")
	f.queue.add("p-manager", 2, "stale two")
	f.queue.add("p-manager", 3, "live")
	f.tick()
	if got := strings.Join(f.texts(), ","); got != "p-manager:live" {
		t.Fatalf("delivered %q, want only the live text", got)
	}
	if fmt.Sprint(f.queue.marks) != "[1 2 3]" {
		t.Errorf("marks = %v, want both stale rows then the typed one", f.queue.marks)
	}
}

// TestQueueObsoleteAllDroppedEvenWhenPaneBusy: a stale-only queue drains and
// types nothing, whatever the pane is doing.
func TestQueueObsoleteAllDroppedEvenWhenPaneBusy(t *testing.T) {
	f := newQueueFixture()
	f.obs.WithQueueObsolete(obsoletePrefix)
	f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Status: "working"}
	f.queue.add("p-manager", 1, "stale one")
	f.queue.add("p-manager", 2, "stale two")
	f.tick()
	if f.qp.attempts != 0 || f.qp.reads != 0 {
		t.Errorf("delivered to a busy pane: attempts %d reads %d", f.qp.attempts, f.qp.reads)
	}
	if fmt.Sprint(f.queue.marks) != "[1 2]" {
		t.Errorf("marks = %v, want both stale rows", f.queue.marks)
	}
	if p, _ := f.queue.PendingPaneMessages("p-manager"); len(p) != 0 {
		t.Errorf("rows left pending: %v", p)
	}
}

// TestQueueObsoleteMarkFailureStopsTheTick: a failed mark is one warning, types
// nothing, and leaves the row in the queue.
func TestQueueObsoleteMarkFailureStopsTheTick(t *testing.T) {
	f := newQueueFixture()
	f.obs.WithQueueObsolete(obsoletePrefix)
	f.queue.add("p-manager", 1, "stale one")
	f.queue.add("p-manager", 2, "live text")
	f.queue.markErr = errors.New("db locked")
	f.tick()
	if f.qp.attempts != 0 {
		t.Errorf("typed %d rows after a failed mark, want none", f.qp.attempts)
	}
	if len(f.queue.marks) != 0 {
		t.Errorf("marks = %v, want none", f.queue.marks)
	}
	if len(f.warnings) != 1 || !strings.Contains(f.warnings[0], "db locked") {
		t.Errorf("warnings = %v, want one naming the failure", f.warnings)
	}
	if p, _ := f.queue.PendingPaneMessages("p-manager"); len(p) != 2 {
		t.Errorf("pending = %v, want both rows kept", p)
	}
}

// TestQueueObsoleteNilKeepsTodaysBehaviour: without the func the drain types
// one row per tick, as before.
func TestQueueObsoleteNilKeepsTodaysBehaviour(t *testing.T) {
	f := newQueueFixture()
	f.obs.WithQueueObsolete(nil)
	f.queue.add("p-manager", 1, "stale stop notice")
	f.queue.add("p-manager", 2, "live text")
	f.tick()
	if got := strings.Join(f.texts(), ","); got != "p-manager:stale stop notice" {
		t.Fatalf("tick 1 delivered %q, want the oldest row", got)
	}
	f.tick()
	if got := strings.Join(f.texts(), ","); got != "p-manager:stale stop notice,p-manager:live text" {
		t.Errorf("delivered %q, want one row per tick", got)
	}
	if fmt.Sprint(f.queue.marks) != "[1 2]" {
		t.Errorf("marks = %v, want only the typed rows", f.queue.marks)
	}
}

// TestQueueObsoleteKeepsNativeAckForTheNextRow: the ack kept for row 2 survives
// the drop of row 1, because the head check reads the first non-stale row.
func TestQueueObsoleteKeepsNativeAckForTheNextRow(t *testing.T) {
	f := newQueueFixture()
	f.obs.WithQueueObsolete(obsoletePrefix)
	f.obs.nativeAcked = map[string]nativeAck{"manager": {id: 2}}
	f.queue.add("p-manager", 1, "stale stop notice")
	f.queue.add("p-manager", 2, "live text")
	f.tick()
	if got := strings.Join(f.texts(), ","); got != "p-manager:live text" {
		t.Fatalf("delivered %q, want only the live text", got)
	}
	if fmt.Sprint(f.queue.marks) != "[1 2]" {
		t.Errorf("marks = %v, want the stale row and the typed one", f.queue.marks)
	}
	if ack, ok := f.obs.nativeAcked["manager"]; !ok || ack.id != 2 {
		t.Errorf("ack = %+v, %v; want the ack for row 2 kept", ack, ok)
	}
}
