package seat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// The native route of the queue drain (T-461): a queued message for a Pi seat
// pane goes to the session's own socket before the Claude-oriented input-line
// guard and before any typing. The queued text is sent literally; no inbox file
// is read or deleted, and the backlog keeps its order.
//
// The attempt is reserved in the queue's durable record before any byte leaves.
// A failure before a byte releases the reservation and the guarded typed path
// applies. A possible send leaves it in place: the row keeps its place and is
// never resent automatically, because a resend could deliver it twice and a
// skip would lose it.

// NativeClaim is the durable record of one native attempt on a queued message.
type NativeClaim struct {
	// Session is the Pi session file the attempt was addressed to.
	Session string
	// DeliveryID is the stable id the attempt carried.
	DeliveryID string
	// Sent is true when the receiver acked the attempt.
	Sent bool
}

// nativeAck is a row the receiver acked whose durable mark did not land. The
// ack is known, so the row is marked from here and never sent again.
type nativeAck struct {
	id    int64
	claim NativeClaim
}

// PaneQueueNative is the optional durable record store of the queue drain. A
// queue that does not implement it never takes the native path: an attempt it
// cannot record is one it cannot recover after a crash.
type PaneQueueNative interface {
	// PaneMessageNativeClaim returns the record of message id, if any.
	PaneMessageNativeClaim(id int64) (NativeClaim, bool, error)
	// ClaimPaneMessageNative reserves the attempt of message id. It returns
	// false when a record already exists.
	ClaimPaneMessageNative(id int64, session, deliveryID string, now time.Time) (bool, error)
	// MarkPaneMessageNativeSent records that the receiver acked the attempt.
	MarkPaneMessageNativeSent(id int64, session, deliveryID string, now time.Time) error
	// MarkPaneMessageNativeDelivered marks the message delivered and drops its
	// record in one step.
	MarkPaneMessageNativeDelivered(id int64, now time.Time) error
	// ReleasePaneMessageNative drops the record of a safe pre-send failure.
	ReleasePaneMessageNative(id int64) error
}

// NativeOutcome is what one native send did.
type NativeOutcome int

const (
	// NativeAcked: the receiver acked the text. Nothing may be typed.
	NativeAcked NativeOutcome = iota
	// NativeNotSent: nothing reached the receiver. The guarded typed path
	// applies.
	NativeNotSent
	// NativeUncertain: the frame may have reached the receiver. Nothing may be
	// typed and the message is never sent again automatically.
	NativeUncertain
)

// QueueNative is the native route of the queue drain: the Pi session socket of
// a seat pane. The app passes an adapter over the deliver package
// (loop.QueueNative); a test passes a fake.
type QueueNative interface {
	// Admit reports an error unless the pane belongs to the repository or is
	// a seat pane another repository shares with it (herdr.Owned.Admit).
	Admit(ctx context.Context, pane string) (herdr.Admission, error)
	// NativeTarget resolves the Pi target of the message row in pane, whose
	// session the caller already read. It returns the session file the delivery
	// id is scoped to and the stable delivery id of the row, or the reason the
	// pane has no usable target.
	NativeTarget(pane string, row int64, ps herdr.PaneSession) (session, deliveryID, why string)
	// NativeSend sends text with the reserved delivery id to the target of the
	// pane session the caller already read, so the send reaches the session the
	// delivery id was scoped to.
	NativeSend(ctx context.Context, pane, text, deliveryID string, ps herdr.PaneSession) NativeOutcome
}

// WithQueueNative turns on the native route of the queue drain. Without it, or
// without a queue that records attempts, every queued message is typed as
// before.
func (o *Seats) WithQueueNative(native QueueNative) {
	o.queueNative = native
}

// nativeOne takes the native route of the oldest queued message of one seat. It
// reports whether the seat's tick is used up: true when the message was acked,
// when an earlier attempt is unconfirmed, or when the attempt could not be
// recorded. false means nothing reached the receiver and the guarded typed path
// applies.
//
// a and admitErr are the admission of pane (sharedRow): a refused pane takes the
// guarded path, which refuses it with the same check; a shared seat that its own
// repository refreshes spends the tick and the row waits. The row of a shared
// seat already carries its tag and is sent as it is.
func (o *Seats) nativeOne(ctx context.Context, now time.Time, s Seat, pane string, first QueuedMessage, ps herdr.PaneSession, a herdr.Admission, admitErr error, warnings *[]string) bool {
	if o.queueNative == nil {
		return false
	}
	claims, ok := o.queue.(PaneQueueNative)
	if !ok {
		return false
	}
	if ack, ok := o.nativeAcked[s.Name]; ok && ack.id == first.ID {
		return o.nativeAckRetry(now, s, first, ack.claim, claims, warnings)
	}
	claim, found, err := claims.PaneMessageNativeClaim(first.ID)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d native record: %v", s.Name, first.ID, err))
		return true
	}
	if found {
		return o.nativeRecorded(now, s, first, claim, claims, warnings)
	}
	if admitErr != nil {
		// The typed path refuses the same pane with the same check, so the
		// refusal keeps one code path and one warning.
		return false
	}
	if a.Held {
		return true
	}
	session, deliveryID, why := o.queueNative.NativeTarget(pane, first.ID, ps)
	if why != "" {
		// No usable target: the guarded typed path applies, as before.
		return false
	}
	// Reserve the attempt before any byte leaves, so a crash between the
	// reservation and the send leaves an honest record of an unknown outcome.
	reserved, err := claims.ClaimPaneMessageNative(first.ID, session, deliveryID, now)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d native record: %v", s.Name, first.ID, err))
		return true
	}
	if !reserved {
		// Another attempt recorded the row between the read and the claim. Its
		// record decides, exactly as if it had been read above.
		claim, found, err := claims.PaneMessageNativeClaim(first.ID)
		if err != nil {
			o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d native record: %v", s.Name, first.ID, err))
			return true
		}
		if !found {
			o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d native record: the reservation was refused and no record was found", s.Name, first.ID))
			return true
		}
		return o.nativeRecorded(now, s, first, claim, claims, warnings)
	}
	switch o.queueNative.NativeSend(ctx, pane, first.Text, deliveryID, ps) {
	case NativeAcked:
		// The ack is known from here on, whatever the ledger does next: the row
		// must be marked and never sent again.
		ack := NativeClaim{Session: session, DeliveryID: deliveryID, Sent: true}
		if err := claims.MarkPaneMessageNativeSent(first.ID, session, deliveryID, now); err != nil {
			o.rememberNativeAck(s.Name, first.ID, ack)
			o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d native record: %v", s.Name, first.ID, err))
		}
		if err := claims.MarkPaneMessageNativeDelivered(first.ID, now); err != nil {
			// The ack is kept in memory, so the next tick retries the mark even
			// when the record never learned it. A restart falls back to the
			// record, which then reads as unconfirmed and is not resent.
			o.rememberNativeAck(s.Name, first.ID, ack)
			o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d: %v", s.Name, first.ID, err))
		} else {
			delete(o.nativeAcked, s.Name)
		}
		return true
	case NativeNotSent:
		if err := claims.ReleasePaneMessageNative(first.ID); err != nil {
			o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d native record: %v", s.Name, first.ID, err))
			return true
		}
		return false
	default:
		// NativeUncertain, and any outcome this code does not know: the frame
		// may have arrived, so nothing is typed and nothing is resent.
		o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d: the native delivery to %s is unconfirmed (delivery %s, session %s); it is not resent, and the queue waits behind it", s.Name, first.ID, pane, deliveryID, session))
		return true
	}
}

// nativeAckRetry retries the mark of a row the receiver acked in an earlier
// tick, from memory. The durable record may still read as unconfirmed because
// the write that would have said otherwise failed; the ack is known, so the row
// is marked and never sent again. A failed retry keeps the entry for the next
// tick.
func (o *Seats) nativeAckRetry(now time.Time, s Seat, first QueuedMessage, claim NativeClaim, claims PaneQueueNative, warnings *[]string) bool {
	if err := claims.MarkPaneMessageNativeSent(first.ID, claim.Session, claim.DeliveryID, now); err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d native record: %v", s.Name, first.ID, err))
		return true
	}
	if err := claims.MarkPaneMessageNativeDelivered(first.ID, now); err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d: %v", s.Name, first.ID, err))
		return true
	}
	delete(o.nativeAcked, s.Name)
	return true
}

// rememberNativeAck keeps the ack of a row whose durable mark did not land.
func (o *Seats) rememberNativeAck(seat string, id int64, claim NativeClaim) {
	if o.nativeAcked == nil {
		o.nativeAcked = map[string]nativeAck{}
	}
	o.nativeAcked[seat] = nativeAck{id: id, claim: claim}
}

// nativeRecorded acts on the durable record of an earlier attempt. A record the
// receiver acked is marked delivered here, so a lost mark recovers on the next
// tick and after a restart without a second send. Any other record is an
// attempt whose outcome is unknown: the message keeps its place, is not sent
// again, and the warning names the session it was addressed to, so a new session
// in the pane never inherits the attempt.
func (o *Seats) nativeRecorded(now time.Time, s Seat, first QueuedMessage, claim NativeClaim, claims PaneQueueNative, warnings *[]string) bool {
	if claim.Sent {
		if err := claims.MarkPaneMessageNativeDelivered(first.ID, now); err != nil {
			o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d: %v", s.Name, first.ID, err))
		}
		return true
	}
	o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d: the native delivery to session %s is unconfirmed (delivery %s); it is not resent, and the queue waits behind it", s.Name, first.ID, claim.Session, claim.DeliveryID))
	return true
}

// sharedRow admits pane for the native route. done is true when the seat's
// tick is used up with nothing typed or sent: a pane shared as another seat
// than s (B's settings changed since the drain read them) leaves the row
// waiting; an untagged row of a shared seat pane, queued while the pane was not
// shared (a reused pane id), is marked delivered, any native record of it
// dropped in the same step, and then warned once by name. Without the native
// route nothing is admitted here and the typed path keeps its own check.
func (o *Seats) sharedRow(ctx context.Context, now time.Time, s Seat, pane string, first QueuedMessage, warnings *[]string) (a herdr.Admission, admitErr error, done bool) {
	if o.queueNative == nil {
		return herdr.Admission{}, nil, false
	}
	a, admitErr = o.queueNative.Admit(ctx, pane)
	if admitErr != nil || a.Home == "" {
		return a, admitErr, false
	}
	if a.Seat != s.Name {
		return a, admitErr, true
	}
	if strings.HasPrefix(first.Text, a.Tag) {
		return a, admitErr, false
	}
	mark := o.queue.MarkPaneMessageDelivered
	if claims, ok := o.queue.(PaneQueueNative); ok {
		mark = claims.MarkPaneMessageNativeDelivered
	}
	if err := mark(first.ID, now); err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d: %v", s.Name, first.ID, err))
		return a, admitErr, true
	}
	o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d: pane %s is a seat of %s now and the row has no tag %q; dropped, not typed", s.Name, first.ID, pane, a.Home, a.Tag))
	return a, admitErr, true
}
