package seat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// nativeQueue is an in-memory PaneQueue with the durable record of a native
// attempt. It is the queue of the native drain tests.
type nativeQueue struct {
	msgs     []fakeQueued
	marks    []int64
	claims   map[int64]NativeClaim
	released []int64
	// claimErr, markSentErr and markDeliveredErr fail the matching write.
	claimErr         error
	markSentErr      error
	markDeliveredErr error
	// failMarkWrites fails both mark writes, as a ledger that is briefly
	// unavailable does.
	failMarkWrites bool
	// claimRace makes the reservation report false, as a second attempt that
	// recorded the row first would.
	claimRace bool
}

func newNativeQueue() *nativeQueue {
	return &nativeQueue{claims: map[int64]NativeClaim{}}
}

func (q *nativeQueue) add(pane string, id int64, text string) {
	q.msgs = append(q.msgs, fakeQueued{QueuedMessage: QueuedMessage{ID: id, Text: text}, pane: pane})
}

func (q *nativeQueue) PendingPaneMessages(pane string) ([]QueuedMessage, error) {
	var out []QueuedMessage
	for _, m := range q.msgs {
		if m.pane == pane && !m.delivered {
			out = append(out, m.QueuedMessage)
		}
	}
	return out, nil
}

func (q *nativeQueue) MarkPaneMessageDelivered(id int64, _ time.Time) error {
	for i := range q.msgs {
		if q.msgs[i].ID == id {
			q.msgs[i].delivered = true
			q.marks = append(q.marks, id)
			return nil
		}
	}
	return fmt.Errorf("no message %d", id)
}

func (q *nativeQueue) PaneMessageNativeClaim(id int64) (NativeClaim, bool, error) {
	c, ok := q.claims[id]
	return c, ok, nil
}

func (q *nativeQueue) ClaimPaneMessageNative(id int64, session, deliveryID string, _ time.Time) (bool, error) {
	if q.claimErr != nil {
		return false, q.claimErr
	}
	if q.claimRace {
		q.claims[id] = NativeClaim{Session: session, DeliveryID: deliveryID}
		return false, nil
	}
	if _, ok := q.claims[id]; ok {
		return false, nil
	}
	q.claims[id] = NativeClaim{Session: session, DeliveryID: deliveryID}
	return true, nil
}

func (q *nativeQueue) MarkPaneMessageNativeSent(id int64, session, deliveryID string, _ time.Time) error {
	if q.failMarkWrites {
		return errors.New("ledger is busy")
	}
	if q.markSentErr != nil {
		return q.markSentErr
	}
	q.claims[id] = NativeClaim{Session: session, DeliveryID: deliveryID, Sent: true}
	return nil
}

func (q *nativeQueue) MarkPaneMessageNativeDelivered(id int64, now time.Time) error {
	if q.failMarkWrites {
		return errors.New("ledger is busy")
	}
	if q.markDeliveredErr != nil {
		return q.markDeliveredErr
	}
	if err := q.MarkPaneMessageDelivered(id, now); err != nil {
		return err
	}
	delete(q.claims, id)
	return nil
}

func (q *nativeQueue) ReleasePaneMessageNative(id int64) error {
	delete(q.claims, id)
	q.released = append(q.released, id)
	return nil
}

// nativeRoute is a QueueNative fake: one fixed outcome, and the sends it saw.
type nativeRoute struct {
	ownsErr   error
	admission herdr.Admission
	why       string
	outcome   NativeOutcome
	sends     []string
}

func (n *nativeRoute) Admit(context.Context, string) (herdr.Admission, error) {
	if n.ownsErr != nil {
		return herdr.Admission{}, n.ownsErr
	}
	return n.admission, nil
}

func (n *nativeRoute) NativeTarget(_ string, row int64, _ herdr.PaneSession) (string, string, string) {
	if n.why != "" {
		return "", "", n.why
	}
	return "session.jsonl", fmt.Sprintf("id-%d", row), ""
}

func (n *nativeRoute) NativeSend(_ context.Context, _, text, _ string, _ herdr.PaneSession) NativeOutcome {
	n.sends = append(n.sends, text)
	return n.outcome
}

// nativeFixture is a seat observer over the native queue and route fakes.
type nativeFixture struct {
	panes    *fakeSeatPanes
	settings *fakeSeatSettings
	queue    *nativeQueue
	route    *nativeRoute
	qp       *fakeQueuePanes
	obs      *Seats
	warnings []string
	now      time.Time
}

func newNativeFixture() *nativeFixture {
	f := &nativeFixture{
		panes: &fakeSeatPanes{
			sessions: map[string]herdr.PaneSession{
				"p-manager": {Exists: true, Agent: "pi", Status: "idle"},
			},
			errs: map[string]error{},
		},
		settings: &fakeSeatSettings{values: map[string]string{"manager.pane": "p-manager"}},
		queue:    newNativeQueue(),
		route:    &nativeRoute{outcome: NativeAcked},
		qp:       &fakeQueuePanes{deliverErr: map[string]error{}},
		now:      time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC),
	}
	f.restart()
	return f
}

// restart builds a new observer over the same queue, as a restarted watchdog
// does: the durable records carry over, the memory does not.
func (f *nativeFixture) restart() {
	f.obs = New(Config{
		Panes:    f.panes,
		Settings: f.settings,
		Seats:    DefaultSeats("manager", "manager.pane", "architect", "architect.pane"),
		Rows:     &fakeJobRows{},
	})
	f.obs.WithQueue(f.queue, f.qp, func(string) bool { return true })
	f.obs.WithQueueNative(f.route)
}

func (f *nativeFixture) tick() {
	f.now = f.now.Add(30 * time.Second)
	f.obs.ObserveQueue(context.Background(), f.now, &f.warnings)
}

func (f *nativeFixture) warned(sub string) bool {
	return strings.Contains(strings.Join(f.warnings, "\n"), sub)
}

// TestQueueNativeAckedMarksOnce: an acked native send marks the row and types
// nothing.
func TestQueueNativeAckedMarksOnce(t *testing.T) {
	f := newNativeFixture()
	f.queue.add("p-manager", 1, "first")
	f.queue.add("p-manager", 2, "second")
	f.tick()
	if got := strings.Join(f.route.sends, ","); got != "first" {
		t.Fatalf("native sends = %q, want only the oldest", got)
	}
	if len(f.qp.delivered) != 0 {
		t.Errorf("typed %v, want nothing after an ack", f.qp.delivered)
	}
	if fmt.Sprint(f.queue.marks) != "[1]" {
		t.Errorf("marks = %v, want the acked row once", f.queue.marks)
	}
	if _, ok := f.queue.claims[1]; ok {
		t.Error("the record of the acked row was kept")
	}
	f.tick()
	if got := strings.Join(f.route.sends, ","); got != "first,second" {
		t.Errorf("native sends = %q, want the next row on the next tick", got)
	}
}

// TestQueueNativeUncertainKeepsHead: a send that may have arrived keeps the row
// and its record, types nothing, and is never sent again.
func TestQueueNativeUncertainKeepsHead(t *testing.T) {
	f := newNativeFixture()
	f.route.outcome = NativeUncertain
	f.queue.add("p-manager", 1, "first")
	f.queue.add("p-manager", 2, "second")
	f.tick()
	if len(f.route.sends) != 1 {
		t.Fatalf("native sends = %v, want one attempt", f.route.sends)
	}
	if len(f.qp.delivered) != 0 {
		t.Errorf("typed %v after an uncertain send, want nothing", f.qp.delivered)
	}
	if len(f.queue.marks) != 0 {
		t.Errorf("marks = %v, want none", f.queue.marks)
	}
	if c, ok := f.queue.claims[1]; !ok || c.Sent {
		t.Errorf("record = %+v, %v; want the unconfirmed attempt kept", c, ok)
	}
	if !f.warned("unconfirmed") {
		t.Errorf("warnings = %v, want the unconfirmed delivery named", f.warnings)
	}
	f.tick()
	if len(f.route.sends) != 1 {
		t.Errorf("native sends = %v, want no resend", f.route.sends)
	}
	if len(f.qp.delivered) != 0 {
		t.Errorf("typed %v, want nothing", f.qp.delivered)
	}
}

// TestQueueNativeNotSentFallsBack: a send that reached nothing releases the
// record and the guarded typed path delivers, as before. The fixture is a known
// non-Pi pane; the Pi counterpart is in TestQueuePiRefusalNeverReadsEditor.
func TestQueueNativeNotSentFallsBack(t *testing.T) {
	f := newNativeFixture()
	f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Agent: "claude", Status: "idle"}
	f.route.outcome = NativeNotSent
	f.queue.add("p-manager", 1, "first")
	f.tick()
	if len(f.route.sends) != 1 {
		t.Fatalf("native sends = %v, want one attempt", f.route.sends)
	}
	if len(f.qp.delivered) != 1 || f.qp.delivered[0].text != "first" {
		t.Fatalf("typed = %+v, want the guarded fallback", f.qp.delivered)
	}
	if _, ok := f.queue.claims[1]; ok {
		t.Error("the record of a safe pre-send failure was kept")
	}
	if fmt.Sprint(f.queue.released) != "[1]" {
		t.Errorf("released = %v, want the reservation released", f.queue.released)
	}
}

// TestQueueNativeNoTargetFallsBack: a pane with no usable target never sends
// natively and keeps the guarded path. The fixture is a known non-Pi pane; the
// Pi counterpart is in TestQueuePiRefusalNeverReadsEditor.
func TestQueueNativeNoTargetFallsBack(t *testing.T) {
	f := newNativeFixture()
	f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Agent: "claude", Status: "idle"}
	f.route.why = "the pane holds agent \"claude\", not pi"
	f.queue.add("p-manager", 1, "first")
	f.tick()
	if len(f.route.sends) != 0 {
		t.Errorf("native sends = %v, want none", f.route.sends)
	}
	if len(f.qp.delivered) != 1 {
		t.Errorf("typed = %+v, want the guarded path", f.qp.delivered)
	}
	if len(f.queue.claims) != 0 {
		t.Errorf("records = %v, want none", f.queue.claims)
	}
}

// TestQueueNativeForeignPaneFallsBack: a pane of another repository is not sent
// natively; the typed path refuses it with the same check.
func TestQueueNativeForeignPaneFallsBack(t *testing.T) {
	f := newNativeFixture()
	f.route.ownsErr = errors.New("pane owner: pane p-manager is in /other, not in repo /repo")
	f.queue.add("p-manager", 1, "first")
	f.tick()
	if len(f.route.sends) != 0 {
		t.Errorf("native sends = %v, want none", f.route.sends)
	}
	if len(f.queue.claims) != 0 {
		t.Errorf("records = %v, want none", f.queue.claims)
	}
}

// TestQueueNativeSentRecordRecoversTheMark: a record the receiver acked is
// marked from the record, with no second send.
func TestQueueNativeSentRecordRecoversTheMark(t *testing.T) {
	f := newNativeFixture()
	f.queue.add("p-manager", 1, "first")
	f.queue.claims[1] = NativeClaim{Session: "session.jsonl", DeliveryID: "id-1", Sent: true}
	f.tick()
	if len(f.route.sends) != 0 {
		t.Errorf("native sends = %v, want none", f.route.sends)
	}
	if fmt.Sprint(f.queue.marks) != "[1]" {
		t.Errorf("marks = %v, want the acked row marked", f.queue.marks)
	}
	if _, ok := f.queue.claims[1]; ok {
		t.Error("the record was kept after the mark")
	}
}

// TestQueueNativeClaimRaceActsOnTheRecord: a reservation that loses the race
// acts on the record that won, and never sends.
func TestQueueNativeClaimRaceActsOnTheRecord(t *testing.T) {
	f := newNativeFixture()
	f.queue.claimRace = true
	f.queue.add("p-manager", 1, "first")
	f.tick()
	if len(f.route.sends) != 0 {
		t.Errorf("native sends = %v, want none", f.route.sends)
	}
	if len(f.qp.delivered) != 0 {
		t.Errorf("typed %v, want nothing", f.qp.delivered)
	}
	if !f.warned("unconfirmed") {
		t.Errorf("warnings = %v, want the unconfirmed delivery named", f.warnings)
	}
}

// TestQueueNativeRecordErrorsFailClosed: a record that cannot be read or
// written stops the seat's tick without a send and without typing.
func TestQueueNativeRecordErrorsFailClosed(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(f *nativeFixture)
	}{
		{"claim fails", func(f *nativeFixture) { f.queue.claimErr = errors.New("ledger is busy") }},
		{"mark sent fails", func(f *nativeFixture) { f.queue.markSentErr = errors.New("ledger is busy") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newNativeFixture()
			tc.setup(f)
			f.queue.add("p-manager", 1, "first")
			f.tick()
			if len(f.qp.delivered) != 0 {
				t.Errorf("typed %v, want nothing", f.qp.delivered)
			}
			if !f.warned("native record") {
				t.Errorf("warnings = %v, want the record failure named", f.warnings)
			}
		})
	}
}

// TestQueueNativeAckSurvivesBothLedgerWritesFailing: the receiver acked, but
// both durable writes failed. The ack is kept in memory, so the next tick marks
// the row, sends nothing, and the row behind it follows on the tick after that.
func TestQueueNativeAckSurvivesBothLedgerWritesFailing(t *testing.T) {
	f := newNativeFixture()
	f.queue.failMarkWrites = true
	f.queue.add("p-manager", 1, "first")
	f.queue.add("p-manager", 2, "second")
	f.tick()
	if got := strings.Join(f.route.sends, ","); got != "first" {
		t.Fatalf("native sends = %q, want one attempt", got)
	}
	if len(f.queue.marks) != 0 {
		t.Fatalf("marks = %v, want none while the ledger fails", f.queue.marks)
	}
	if len(f.qp.delivered) != 0 {
		t.Errorf("typed %v, want nothing", f.qp.delivered)
	}
	if c, ok := f.queue.claims[1]; !ok || c.Sent {
		t.Fatalf("record = %+v, %v; want the reserved attempt", c, ok)
	}

	// Storage recovers: the same observer marks the acked row, with no resend.
	f.queue.failMarkWrites = false
	f.tick()
	if got := strings.Join(f.route.sends, ","); got != "first" {
		t.Errorf("native sends = %q, want no resend", got)
	}
	if fmt.Sprint(f.queue.marks) != "[1]" {
		t.Errorf("marks = %v, want the acked row marked from the kept ack", f.queue.marks)
	}
	if _, ok := f.queue.claims[1]; ok {
		t.Error("the record was kept after the mark")
	}
	if len(f.qp.delivered) != 0 {
		t.Errorf("typed %v, want nothing", f.qp.delivered)
	}

	// The queue moves on.
	f.tick()
	if got := strings.Join(f.route.sends, ","); got != "first,second" {
		t.Errorf("native sends = %q, want the next row on the next tick", got)
	}
}

// TestQueueNativeAckMemoryDoesNotSurviveRestart: the kept ack is memory only. A
// restart falls back to the durable record, which still reads as unconfirmed, so
// the row is not resent and not typed.
func TestQueueNativeAckMemoryDoesNotSurviveRestart(t *testing.T) {
	f := newNativeFixture()
	f.queue.failMarkWrites = true
	f.queue.add("p-manager", 1, "first")
	f.tick()
	if got := strings.Join(f.route.sends, ","); got != "first" {
		t.Fatalf("native sends = %q, want one attempt", got)
	}

	f.restart()
	f.queue.failMarkWrites = false
	f.tick()
	if got := strings.Join(f.route.sends, ","); got != "first" {
		t.Errorf("native sends = %q, want no resend after a restart", got)
	}
	if len(f.queue.marks) != 0 {
		t.Errorf("marks = %v, want none: the durable record is unconfirmed", f.queue.marks)
	}
	if len(f.qp.delivered) != 0 {
		t.Errorf("typed %v, want nothing", f.qp.delivered)
	}
	if !f.warned("unconfirmed") {
		t.Errorf("warnings = %v, want the unconfirmed delivery named", f.warnings)
	}
	if c, ok := f.queue.claims[1]; !ok || c.Sent {
		t.Errorf("record = %+v, %v; want the unconfirmed attempt kept", c, ok)
	}
}

// plainQueue is a PaneQueue without the durable native record, as a queue the
// drain cannot recover an attempt from.
type plainQueue struct{ inner *nativeQueue }

func (q plainQueue) PendingPaneMessages(pane string) ([]QueuedMessage, error) {
	return q.inner.PendingPaneMessages(pane)
}

func (q plainQueue) MarkPaneMessageDelivered(id int64, now time.Time) error {
	return q.inner.MarkPaneMessageDelivered(id, now)
}

// TestQueuePiRefusalNeverReadsEditor: when the native route declines a message
// for a Pi pane, the tick is spent without reading the screen, typing or marking
// the head. A known non-Pi pane keeps the guarded fallback.
func TestQueuePiRefusalNeverReadsEditor(t *testing.T) {
	cases := []struct {
		name  string
		setup func(f *nativeFixture)
	}{
		{"no native target", func(f *nativeFixture) { f.route.why = "herdr reports no terminal id for the pane" }},
		{"ownership refusal", func(f *nativeFixture) {
			f.route.ownsErr = errors.New("pane owner: pane p-manager is in /other, not in repo /repo")
		}},
		{"safe pre-send failure", func(f *nativeFixture) { f.route.outcome = NativeNotSent }},
		{"absent native route", func(f *nativeFixture) { f.obs.WithQueueNative(nil) }},
		{"no claim store", func(f *nativeFixture) {
			f.obs.WithQueue(plainQueue{f.queue}, f.qp, func(string) bool { return true })
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newNativeFixture()
			tc.setup(f)
			f.queue.add("p-manager", 1, "first")
			f.queue.add("p-manager", 2, "second")
			f.tick()
			if f.qp.reads != 0 {
				t.Errorf("ReadANSI calls = %d, want none for a Pi pane", f.qp.reads)
			}
			if len(f.qp.delivered) != 0 || f.qp.attempts != 0 {
				t.Errorf("typed %+v, want nothing", f.qp.delivered)
			}
			if len(f.queue.marks) != 0 {
				t.Errorf("marks = %v, want none: the head is not delivered", f.queue.marks)
			}
			msgs, err := f.queue.PendingPaneMessages("p-manager")
			if err != nil || len(msgs) != 2 || msgs[0].ID != 1 {
				t.Fatalf("queue = %+v, %v; want both rows with the head kept", msgs, err)
			}
		})
	}

	t.Run("known non-Pi pane keeps the guarded fallback", func(t *testing.T) {
		f := newNativeFixture()
		f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Agent: "claude", Status: "idle"}
		f.route.why = "the pane holds agent \"claude\", not pi"
		f.queue.add("p-manager", 1, "first")
		f.tick()
		if f.qp.reads != 1 {
			t.Errorf("ReadANSI calls = %d, want one guarded read", f.qp.reads)
		}
		if len(f.qp.delivered) != 1 || f.qp.delivered[0].text != "first" {
			t.Errorf("typed %+v, want the guarded fallback", f.qp.delivered)
		}
	})
}

// TestQueueNativeSharedSeat: a tagged row of a shared seat pane is sent as
// queued; a held seat or a pane shared as another seat leaves the row waiting;
// an untagged row is marked, its native record dropped, warned once and never
// sent; a refused admission still takes the guarded typed path of a non-Pi pane.
func TestQueueNativeSharedSeat(t *testing.T) {
	shared := herdr.Admission{Tag: "[b] ", Seat: "manager", Home: "/a"}
	// fixture queues text as row 1 of an agent pane ("" keeps pi) admitted as a.
	fixture := func(agent string, a herdr.Admission, text string) *nativeFixture {
		f := newNativeFixture()
		if agent != "" {
			f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Agent: agent, Status: "idle"}
		}
		f.route.admission = a
		f.queue.add("p-manager", 1, text)
		return f
	}
	f := fixture("", shared, "[b] first")
	f.tick()
	if got := strings.Join(f.route.sends, ","); got != "[b] first" || fmt.Sprint(f.queue.marks) != "[1]" {
		t.Fatalf("native sends %q, marks %v; want the tagged row sent as it is and marked", got, f.queue.marks)
	}

	held, other := shared, shared
	held.Held, other.Seat = true, "architect"
	for _, c := range []struct {
		name, agent string
		a           herdr.Admission
	}{{"held", "", held}, {"other seat", "claude", other}} {
		f = fixture(c.agent, c.a, "[b] first")
		f.tick()
		if len(f.route.sends) != 0 || len(f.queue.claims) != 0 || len(f.queue.marks) != 0 || len(f.qp.delivered) != 0 {
			t.Fatalf("%s: sends %v, claims %v, marks %v, typed %v; want the row waiting", c.name, f.route.sends, f.queue.claims, f.queue.marks, f.qp.delivered)
		}
	}

	for _, agent := range []string{"pi", "claude"} {
		f = fixture(agent, shared, "anjir2: untagged")
		f.queue.add("p-manager", 2, "[b] second")
		f.tick()
		if fmt.Sprint(f.queue.marks) != "[1]" || len(f.route.sends) != 0 || len(f.qp.delivered) != 0 {
			t.Fatalf("%s untagged: marks %v, sends %v, typed %v; want the row dropped, nothing sent", agent, f.queue.marks, f.route.sends, f.qp.delivered)
		}
		if want := `seat manager queued message 1: pane p-manager is a seat of /a now and the row has no tag "[b] "; dropped, not typed`; len(f.warnings) != 1 || f.warnings[0] != want {
			t.Errorf("%s untagged: warnings %q, want %q", agent, f.warnings, want)
		}
		f.tick()
		if fmt.Sprint(f.queue.marks) != "[1 2]" || strings.Join(f.route.sends, ",") != "[b] second" {
			t.Errorf("%s: marks %v, sends %v; want the tagged row next", agent, f.queue.marks, f.route.sends)
		}
	}

	f = fixture("", shared, "anjir2: untagged")
	f.queue.claims[1] = NativeClaim{Session: "old.jsonl", DeliveryID: "id-1"}
	f.tick()
	if _, kept := f.queue.claims[1]; kept || fmt.Sprint(f.queue.marks) != "[1]" || len(f.route.sends) != 0 {
		t.Fatalf("untagged with a record: claims %v, marks %v, sends %v; want the row marked and its record dropped", f.queue.claims, f.queue.marks, f.route.sends)
	}

	f = fixture("claude", herdr.Admission{}, "first")
	f.route.ownsErr = errors.New("pane owner: refused")
	f.tick()
	if len(f.route.sends) != 0 || len(f.qp.delivered) != 1 || len(f.queue.claims) != 0 {
		t.Errorf("refused: sends %v, typed %v, claims %v; want the guarded typed path only", f.route.sends, f.qp.delivered, f.queue.claims)
	}
}
