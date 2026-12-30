package seat

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// scriptedMarks is a PaneQueue whose mark of an id fails with the errors
// scripted for it, one per call; a nil entry, or an exhausted script, marks.
type scriptedMarks struct {
	*fakeQueue
	script map[int64][]error
	calls  int
}

func (q *scriptedMarks) MarkPaneMessageDelivered(id int64, now time.Time) error {
	q.calls++
	if errs := q.script[id]; len(errs) > 0 {
		q.script[id] = errs[1:]
		if errs[0] != nil {
			return errs[0]
		}
	}
	return q.fakeQueue.MarkPaneMessageDelivered(id, now)
}

// newRetryFixture is newQueueFixture with a scripted mark in place of the fake queue.
func newRetryFixture(t *testing.T, script map[int64][]error) (*queueFixture, *scriptedMarks) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	f := newQueueFixture()
	q := &scriptedMarks{fakeQueue: f.queue, script: script}
	f.obs.WithQueue(q, f.qp, f.guard)
	return f, q
}

// Tick 1 types the message and its mark fails; tick 2 retries only the mark, so
// the message is typed once and the next one waits for tick 3.
func TestQueueFailedMarkIsRetriedWithoutSecondDelivery(t *testing.T) {
	f, q := newRetryFixture(t, map[int64][]error{1: {errors.New("db locked")}})
	f.queue.add("p-manager", 1, "one")
	f.queue.add("p-manager", 2, "two")

	f.tick()
	if len(f.qp.delivered) != 1 || len(f.queue.marks) != 0 {
		t.Fatalf("tick 1: delivered %v, marks %v", f.texts(), f.queue.marks)
	}
	f.tick()
	if len(f.qp.delivered) != 1 {
		t.Errorf("tick 2 typed the message again: delivered %v", f.texts())
	}
	if fmt.Sprint(f.queue.marks) != "[1]" {
		t.Errorf("after tick 2 marks = %v, want [1]", f.queue.marks)
	}
	if f.qp.attempts != 1 {
		t.Errorf("Deliver calls = %d, want exactly 1", f.qp.attempts)
	}
	f.tick()
	if got := strings.Join(f.texts(), ","); got != "p-manager:one,p-manager:two" {
		t.Errorf("tick 3 delivered %q, want the next message", got)
	}
	if q.calls != 3 {
		t.Errorf("mark calls = %d, want 3 (tick 1 fail, tick 2 retry, tick 3 next)", q.calls)
	}
}

// A mark that keeps failing: each failing tick warns once, and the message is
// never typed a second time.
func TestQueueFailedMarkRepeatedWarnsEachTickAndNeverRetypes(t *testing.T) {
	f, _ := newRetryFixture(t, map[int64][]error{1: {
		errors.New("db locked 1"),
		errors.New("db locked 2"),
		errors.New("db locked 3"),
	}})
	f.queue.add("p-manager", 1, "one")

	for i := 1; i <= 3; i++ {
		f.tick()
	}
	if f.qp.attempts != 1 {
		t.Errorf("Deliver calls = %d, want 1", f.qp.attempts)
	}
	if f.qp.reads != 1 {
		t.Errorf("pane reads = %d, want 1 (the retries read no screen)", f.qp.reads)
	}
	if len(f.warnings) != 3 {
		t.Fatalf("warnings = %v, want one per failing tick", f.warnings)
	}
	for i, w := range f.warnings {
		want := fmt.Sprintf("db locked %d", i+1)
		if !strings.Contains(w, want) || !strings.Contains(w, "queued message 1") {
			t.Errorf("warning %d = %q, want it to name message 1 and %q", i, w, want)
		}
	}
}

// A retry that fails with the same error again repeats no warning.
func TestQueueFailedMarkSameErrorWarnsOnce(t *testing.T) {
	failure := errors.New("db locked")
	f, _ := newRetryFixture(t, map[int64][]error{1: {failure, failure, failure}})
	f.queue.add("p-manager", 1, "one")
	for i := 0; i < 3; i++ {
		f.tick()
	}
	if len(f.warnings) != 1 {
		t.Errorf("warnings = %v, want one", f.warnings)
	}
}

// A failed mark in one seat does not hold back the other seat's delivery.
func TestQueueFailedMarkDoesNotBlockOtherSeat(t *testing.T) {
	f, _ := newRetryFixture(t, map[int64][]error{1: {errors.New("db locked")}})
	f.queue.add("p-manager", 1, "to manager")
	f.queue.add("p-architect", 2, "to architect")
	f.queue.add("p-architect", 3, "to architect 2")

	f.tick()
	f.tick()
	want := "p-manager:to manager,p-architect:to architect,p-architect:to architect 2"
	if got := strings.Join(f.texts(), ","); got != want {
		t.Fatalf("delivered %q, want %q", got, want)
	}
	// Message 1's mark failed on tick 1, so 2 is marked first; 1 follows on tick 2.
	if fmt.Sprint(f.queue.marks) != "[2 1 3]" {
		t.Errorf("marks = %v, want [2 1 3]", f.queue.marks)
	}
}

// When the id came back marked by someone else, the entry is dropped and the
// seat delivers its next message in the same tick.
func TestQueueFailedMarkDroppedWhenNoLongerPending(t *testing.T) {
	f, _ := newRetryFixture(t, map[int64][]error{1: {errors.New("db locked")}})
	f.queue.add("p-manager", 1, "one")
	f.queue.add("p-manager", 2, "two")

	f.tick()
	f.queue.msgs[0].delivered = true // marked by someone else
	f.tick()
	if got := strings.Join(f.texts(), ","); got != "p-manager:one,p-manager:two" {
		t.Errorf("delivered %q, want the next message on tick 2", got)
	}
	f.tick()
	if len(f.qp.delivered) != 2 {
		t.Errorf("a dropped entry was retried: delivered %v", f.texts())
	}
}
