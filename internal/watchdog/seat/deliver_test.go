package seat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/seathold"
)

// fakeQueue is an in-memory PaneQueue: messages in id order, with a delivered
// flag. marks lists the ids marked delivered, in order.
type fakeQueue struct {
	msgs    []fakeQueued
	marks   []int64
	markErr error
}

type fakeQueued struct {
	QueuedMessage
	pane      string
	delivered bool
}

func (q *fakeQueue) add(pane string, id int64, text string) {
	q.msgs = append(q.msgs, fakeQueued{QueuedMessage: QueuedMessage{ID: id, Text: text}, pane: pane})
}

func (q *fakeQueue) PendingPaneMessages(pane string) ([]QueuedMessage, error) {
	var out []QueuedMessage
	for _, m := range q.msgs {
		if m.pane == pane && !m.delivered {
			out = append(out, m.QueuedMessage)
		}
	}
	return out, nil
}

func (q *fakeQueue) MarkPaneMessageDelivered(id int64, _ time.Time) error {
	if q.markErr != nil {
		return q.markErr
	}
	for i := range q.msgs {
		if q.msgs[i].ID == id {
			q.msgs[i].delivered = true
			q.marks = append(q.marks, id)
			return nil
		}
	}
	return fmt.Errorf("no message %d", id)
}

// fakeQueuePanes records each delivery as a jobSend; deliverErr fails them.
type fakeQueuePanes struct {
	delivered  []jobSend
	attempts   int
	deliverErr map[string]error
	readErr    error
	reads      int
}

func (p *fakeQueuePanes) ReadANSI(context.Context, string, int) (string, error) {
	p.reads++
	return "screen", p.readErr
}

func (p *fakeQueuePanes) Deliver(_ context.Context, pane, text string) error {
	p.attempts++
	if err := p.deliverErr[pane]; err != nil {
		return err
	}
	p.delivered = append(p.delivered, jobSend{pane: pane, text: text})
	return nil
}

type queueFixture struct {
	panes    *fakeSeatPanes
	queue    *fakeQueue
	qp       *fakeQueuePanes
	rows     *fakeJobRows
	obs      *Seats
	free     bool
	warnings []string
	now      time.Time
}

func (f *queueFixture) guard(string) bool { return f.free }

func newQueueFixture() *queueFixture {
	f := &queueFixture{
		panes: &fakeSeatPanes{
			sessions: map[string]herdr.PaneSession{
				"p-manager":   {Exists: true, Agent: "claude", Status: "idle"},
				"p-architect": {Exists: true, Agent: "claude", Status: "idle"},
			},
			errs: map[string]error{},
		},
		queue: &fakeQueue{},
		qp:    &fakeQueuePanes{deliverErr: map[string]error{}},
		rows:  &fakeJobRows{},
		free:  true,
		now:   time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC),
	}
	f.obs = New(Config{
		Panes: f.panes,
		Settings: &fakeSeatSettings{values: map[string]string{
			"manager.pane":   "p-manager",
			"architect.pane": "p-architect",
		}},
		Seats: DefaultSeats("manager", "manager.pane", "architect", "architect.pane"),
		Rows:  f.rows,
	})
	f.obs.WithQueue(f.queue, f.qp, f.guard)
	return f
}

func (f *queueFixture) tick() {
	f.now = f.now.Add(30 * time.Second)
	f.obs.ObserveQueue(context.Background(), f.now, &f.warnings)
}

func (f *queueFixture) texts() []string {
	var out []string
	for _, d := range f.qp.delivered {
		out = append(out, d.pane+":"+d.text)
	}
	return out
}

func TestQueueFreePaneDeliversOnePerTickInOrder(t *testing.T) {
	f := newQueueFixture()
	f.queue.add("p-manager", 1, "one")
	f.queue.add("p-manager", 2, "two")
	f.queue.add("p-manager", 3, "three")
	f.tick()
	if got := strings.Join(f.texts(), ","); got != "p-manager:one" {
		t.Fatalf("tick 1 delivered %q, want only the oldest", got)
	}
	f.tick() // a second tick after success delivers the next one
	f.tick()
	if got := strings.Join(f.texts(), ","); got != "p-manager:one,p-manager:two,p-manager:three" {
		t.Fatalf("delivered %q, want id order", got)
	}
	f.tick()
	if len(f.qp.delivered) != 3 {
		t.Errorf("a drained queue delivered again: %v", f.texts())
	}
	if f.rows.attempts != 0 {
		t.Errorf("a delivery wrote %d ledger events, want none (D-96)", f.rows.attempts)
	}
	if fmt.Sprint(f.queue.marks) != "[1 2 3]" {
		t.Errorf("marks = %v", f.queue.marks)
	}
}

func TestQueueDeliversNothingUnlessPaneIsFree(t *testing.T) {
	tests := []struct {
		name  string
		setup func(f *queueFixture)
	}{
		{"working pane", func(f *queueFixture) {
			f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Agent: "claude", Status: "working"}
		}},
		{"blocked pane", func(f *queueFixture) {
			f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Agent: "claude", Status: "blocked"}
		}},
		{"unknown status", func(f *queueFixture) {
			f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Agent: "claude", Status: "unknown"}
		}},
		{"empty status", func(f *queueFixture) {
			f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Agent: "claude"}
		}},
		{"absent pane", func(f *queueFixture) {
			f.panes.sessions["p-manager"] = herdr.PaneSession{}
		}},
		{"occupied input line", func(f *queueFixture) { f.free = false }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newQueueFixture()
			f.queue.add("p-manager", 1, "one")
			tt.setup(f)
			f.tick()
			if f.qp.attempts != 0 || len(f.queue.marks) != 0 {
				t.Errorf("delivered: attempts %d, marks %v", f.qp.attempts, f.queue.marks)
			}
			if p, _ := f.queue.PendingPaneMessages("p-manager"); len(p) != 1 {
				t.Errorf("the message was lost: %v", p)
			}
		})
	}
}

func TestQueueIdleAndDoneAreFree(t *testing.T) {
	for _, status := range []string{"idle", "done"} {
		f := newQueueFixture()
		f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Status: status}
		f.queue.add("p-manager", 1, "one")
		f.tick()
		if len(f.qp.delivered) != 1 {
			t.Errorf("status %s: delivered %v", status, f.texts())
		}
	}
}

func TestQueueFailedDeliveryKeepsMessageAndOrder(t *testing.T) {
	f := newQueueFixture()
	f.queue.add("p-manager", 1, "one")
	f.queue.add("p-manager", 2, "two")
	f.qp.deliverErr["p-manager"] = fmt.Errorf("wrapped: %w", herdr.ErrAgentBlocked)
	f.tick()
	f.tick()
	if len(f.queue.marks) != 0 || len(f.qp.delivered) != 0 {
		t.Fatalf("a failed delivery was recorded: marks %v", f.queue.marks)
	}
	if f.qp.attempts != 2 {
		t.Errorf("attempts = %d, want one per tick (only the first message)", f.qp.attempts)
	}
	if len(f.warnings) != 1 {
		t.Errorf("warnings = %v, want one for the repeated error", f.warnings)
	}
	f.qp.deliverErr["p-manager"] = errors.New("other failure")
	f.tick()
	if len(f.warnings) != 2 {
		t.Errorf("a distinct error is a new warning: %v", f.warnings)
	}
	delete(f.qp.deliverErr, "p-manager")
	f.tick()
	f.tick()
	if got := strings.Join(f.texts(), ","); got != "p-manager:one,p-manager:two" {
		t.Errorf("after recovery delivered %q, want one then two", got)
	}
}

func TestQueueSeatsAreIndependent(t *testing.T) {
	f := newQueueFixture()
	f.queue.add("p-manager", 1, "to manager")
	f.queue.add("p-architect", 2, "to architect")
	f.queue.add("p-architect", 3, "to architect 2")
	f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Status: "blocked"}
	f.tick()
	if got := strings.Join(f.texts(), ","); got != "p-architect:to architect" {
		t.Fatalf("delivered %q, want only the architect's first", got)
	}
	f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Status: "idle"}
	f.tick()
	if got := strings.Join(f.texts(), ","); got != "p-architect:to architect,p-manager:to manager,p-architect:to architect 2" {
		t.Errorf("delivered %q, want one per seat per tick, manager first", got)
	}
}

func TestQueueNothingPendingDoesNothing(t *testing.T) {
	f := newQueueFixture()
	f.tick()
	if f.panes.sessions == nil || f.qp.reads != 0 || f.qp.attempts != 0 || len(f.warnings) != 0 {
		t.Errorf("reads %d attempts %d warnings %v", f.qp.reads, f.qp.attempts, f.warnings)
	}
}

func TestQueueNilPiecesDoNothing(t *testing.T) {
	var nilSeats *Seats
	var w []string
	nilSeats.ObserveQueue(context.Background(), time.Now(), &w)

	f := newQueueFixture()
	f.queue.add("p-manager", 1, "one")
	off := New(Config{Panes: f.panes, Settings: &fakeSeatSettings{values: map[string]string{"manager.pane": "p-manager"}}, Seats: DefaultSeats("manager", "manager.pane", "architect", "architect.pane"), Rows: f.rows})
	off.ObserveQueue(context.Background(), f.now, &w) // WithQueue never called
	off.WithQueue(f.queue, nil, nil)
	off.ObserveQueue(context.Background(), f.now, &w)
	if f.qp.attempts != 0 || len(f.queue.marks) != 0 || len(w) != 0 {
		t.Errorf("a switched-off observer delivered: %d, %v, %v", f.qp.attempts, f.queue.marks, w)
	}
}

func TestQueueTypesTextUnchangedAndWritesNoEvent(t *testing.T) {
	f := newQueueFixture()
	text := strings.Repeat("ä", 70) + "\nline two"
	f.queue.add("p-architect", 1, text)
	f.tick()
	if len(f.qp.delivered) != 1 || f.qp.delivered[0].text != text {
		t.Fatalf("delivered text changed: %v", f.qp.delivered)
	}
	if f.rows.attempts != 0 {
		t.Errorf("ledger events written: %d", f.rows.attempts)
	}
}

// TestQueueMarkFailureIsWarnedAndRowStillWritten: a failed mark is one warning.
func TestQueueMarkFailureIsWarnedAndRowStillWritten(t *testing.T) {
	f := newQueueFixture()
	f.queue.add("p-manager", 1, "one")
	f.queue.markErr = errors.New("db locked")
	f.tick()
	if len(f.warnings) != 1 || !strings.Contains(f.warnings[0], "db locked") {
		t.Errorf("warnings = %v", f.warnings)
	}
}

func TestQueueReadErrorTypesNothing(t *testing.T) {
	f := newQueueFixture()
	f.queue.add("p-manager", 1, "one")
	f.qp.readErr = errors.New("no screen")
	f.tick()
	if f.qp.attempts != 0 || len(f.warnings) != 1 {
		t.Errorf("attempts %d warnings %v", f.qp.attempts, f.warnings)
	}
}

// held marks a seat as being refreshed at the fixture's clock.
func (f *queueFixture) held(seat, state string) {
	values := f.obs.settings.(*fakeSeatSettings).values
	values[seathold.StateKey(seat)] = state
	values[seathold.SinceKey(seat)] = f.now.UTC().Format(time.RFC3339Nano)
}

func TestDrainSkipsHeldSeat(t *testing.T) {
	f := newQueueFixture()
	f.queue.add("p-manager", 1, "one")
	f.held("manager", seathold.StateCleared)
	f.tick()
	if f.qp.attempts != 0 {
		t.Fatalf("a held seat got %d deliveries, want none", f.qp.attempts)
	}
	if p, _ := f.queue.PendingPaneMessages("p-manager"); len(p) != 1 {
		t.Fatalf("the held message was lost: %v", p)
	}
	f.held("manager", "normal")
	f.tick()
	if got := strings.Join(f.texts(), ","); got != "p-manager:one" {
		t.Fatalf("after the hold delivered %q, want the queued line", got)
	}
}
