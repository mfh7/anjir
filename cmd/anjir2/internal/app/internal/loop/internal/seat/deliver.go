package seat

import (
	"context"
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/seathold"
)

// The delivery of queued seat messages (D-74 to D-77). When herdr refused a
// typed message because the agent in a seat pane was blocked on a dialog, the
// sender stored it in the ledger queue. Each tick, ObserveQueue delivers at most
// one of those messages per seat, the oldest, once the pane is free again.
//
// Watchdog mode: the job notices of ObserveJobs know no watchdog mode. They type
// in every mode, dry-run included (like the architect watcher and the refresher,
// they inform the seat, they do not act on a task). Delivery follows the same
// rule: it delivers and marks in dry-run as well.

// QueuedMessage is one message that waits for a seat pane.
type QueuedMessage struct {
	ID   int64
	Text string
}

// PaneQueue is the ledger queue of the seat panes. PendingPaneMessages returns
// the undelivered messages of a pane, oldest first.
type PaneQueue interface {
	PendingPaneMessages(pane string) ([]QueuedMessage, error)
	MarkPaneMessageDelivered(id int64, now time.Time) error
}

// QueuePanes is what the delivery reads from and types into herdr: the screen
// for the input-line guard and the direct delivery. *herdr.Owned satisfies it.
// Deliver never goes through the queue.
type QueuePanes interface {
	ReadANSI(ctx context.Context, pane string, lines int) (string, error)
	Deliver(ctx context.Context, pane, text string) error
}

// WithQueue turns on the delivery of queued messages. A nil guard is
// InputClear. A nil queue or nil panes leaves it off. WithQueueNative adds the
// native route of a Pi seat pane in front of the guard.
func (o *Seats) WithQueue(q PaneQueue, panes QueuePanes, guard InputGuard) {
	if guard == nil {
		guard = InputClear
	}
	o.queue = q
	o.queuePanes = panes
	o.queueGuard = guard
}

// ObserveQueue delivers, for each seat with a pane (manager first), at most one
// queued message, the oldest, when the pane's agent waits for input as herdr
// reports it (an unknown status is not free) and its input line is free. A seat
// being refreshed is skipped until its continue line, then its lines go out in
// order. A successful delivery is marked in the queue (delivered_at is the only
// record, D-96: no ledger event, which the architect feed would forward into the
// queue again). A failed delivery marks nothing: the message stays first in
// line, and the error is one warning. It never fails the tick. A nil Seats, or
// one without its queue pieces, does nothing.
func (o *Seats) ObserveQueue(ctx context.Context, now time.Time, warnings *[]string) {
	if o == nil || o.queue == nil || o.queuePanes == nil || o.seatPanes == nil || o.settings == nil {
		return
	}
	for _, s := range o.seats {
		o.deliverOne(ctx, now, s, warnings)
	}
}

// failedMark is a message typed into pane whose mark did not reach the queue.
type failedMark struct {
	pane string
	id   int64
}

// retryMark retries the mark of the message a seat typed in an earlier tick. It
// reports whether the seat's tick is used up: when the retry is still pending or
// fails, nothing else is delivered to the seat this tick. An id that is no
// longer pending was marked by someone else, so its entry is dropped.
func (o *Seats) retryMark(now time.Time, s Seat, warnings *[]string) bool {
	fm, ok := o.markRetry[s.Name]
	if !ok {
		return false
	}
	msgs, err := o.queue.PendingPaneMessages(fm.pane)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s queue: %v", s.Name, err))
		return true
	}
	pending := false
	for _, m := range msgs {
		pending = pending || m.ID == fm.id
	}
	if !pending {
		delete(o.markRetry, s.Name)
		return false
	}
	if err := o.queue.MarkPaneMessageDelivered(fm.id, now); err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d: %v", s.Name, fm.id, err))
		return true
	}
	delete(o.markRetry, s.Name)
	return true
}

// deliverOne delivers the oldest pending message of one seat, if it may.
func (o *Seats) deliverOne(ctx context.Context, now time.Time, s Seat, warnings *[]string) {
	if o.retryMark(now, s, warnings) {
		return
	}
	pane, ok, err := o.settings.Setting(s.PaneKey)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s queue: %v", s.Name, err))
		return
	}
	if !ok || pane == "" {
		return
	}
	held, err := seathold.Held(o.settings, s.Name, now)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s queue: %v", s.Name, err))
		return
	}
	if held {
		return
	}
	msgs, err := o.queue.PendingPaneMessages(pane)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s queue: %v", s.Name, err))
		return
	}
	if len(msgs) == 0 {
		delete(o.nativeAcked, s.Name)
		return
	}
	// An obsolete row is marked delivered, not typed, before the head is picked:
	// the native-ack check below then reads the first non-obsolete row.
	if o.queueObsolete != nil {
		var done bool
		msgs, done = o.dropObsolete(now, s, msgs, warnings)
		if done {
			return
		}
	}
	first := msgs[0]
	for _, m := range msgs[1:] {
		if m.ID < first.ID {
			first = m
		}
	}
	// An ack kept for a row that is no longer the head names a row that is no
	// longer pending: the durable record, if any, decides the rest.
	if ack, ok := o.nativeAcked[s.Name]; ok && ack.id != first.ID {
		delete(o.nativeAcked, s.Name)
	}
	ps, err := o.seatPanes.PaneSession(ctx, pane)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s pane %s: %v", s.Name, pane, err))
		return
	}
	if !ps.Exists || !herdr.WaitsForInput(ps.Status) {
		return
	}
	// The native route goes before the input-line guard: a native send types
	// nothing, so a Pi screen without the Claude prompt marker is no reason to
	// hold the message. A pre-send failure falls through to the guarded path.
	a, admitErr, done := o.sharedRow(ctx, now, s, pane, first, warnings)
	if done {
		return
	}
	if o.nativeOne(ctx, now, s, pane, first, ps, a, admitErr, warnings) {
		return
	}
	// A Pi seat takes no typed line: when the native route did not take the
	// message (no native support or claim store, a failed proof, no endpoint, a
	// foreign pane or a safe pre-send failure), the row keeps its place and the
	// tick is spent instead of reading the screen and typing. An uncertain
	// attempt already returned above and keeps blocking the head. Only a known
	// non-Pi pane keeps the guarded typed fallback.
	if ps.Exists && ps.Agent == "pi" {
		return
	}
	screen, err := o.queuePanes.ReadANSI(ctx, pane, guardLines)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s pane %s input line: %v", s.Name, pane, err))
		return
	}
	if !o.queueGuard(screen) {
		return
	}
	if err := o.queuePanes.Deliver(ctx, pane, first.Text); err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s pane %s queued message: %v", s.Name, pane, err))
		return
	}
	if err := o.queue.MarkPaneMessageDelivered(first.ID, now); err != nil {
		if o.markRetry == nil {
			o.markRetry = map[string]failedMark{}
		}
		o.markRetry[s.Name] = failedMark{pane: pane, id: first.ID}
		o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d: %v", s.Name, first.ID, err))
	}
}
