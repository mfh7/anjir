package loop

import (
	"context"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/seat"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/deliver"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/proc"
)

// WithJobs turns on the seat background-job observer (D-16); see
// seat.Seats.WithJobs. An observer with no seat observer yet gets an empty one
// that knows this observer's manager pane, so a job escalate can reach the
// manager.
func (o *Observer) WithJobs(panes seat.JobPanes, procs seat.ProcLister, guard seat.InputGuard) {
	if o.seats == nil {
		o.seats = seat.New(seat.Config{Manager: o.manager})
	}
	o.seats.WithJobs(panes, procs, guard)
}

// WithQueue turns on the delivery of the messages queued for a seat pane (D-76);
// see seat.Seats.WithQueue. panes is the owned client (its Deliver never goes
// through the queue), queue the ledger's pending reader and writer, and a nil
// guard is InputClear. Without it the observer behaves as before.
func (o *Observer) WithQueue(panes seat.QueuePanes, queue seat.PaneQueue, guard seat.InputGuard) {
	if o.seats == nil {
		o.seats = seat.New(seat.Config{Manager: o.manager})
	}
	o.seats.WithQueue(queue, panes, guard)
}

// WithQueueNative turns on the native route of the queue drain (T-461); see
// seat.Seats.WithQueueNative. Without it, every queued message is typed as
// before.
func (o *Observer) WithQueueNative(native seat.QueueNative) {
	if o.seats == nil {
		o.seats = seat.New(seat.Config{Manager: o.manager})
	}
	o.seats.WithQueueNative(native)
}

// WithQueueObsolete drops a queued message the seat drain should no longer type
// (D-566); see seat.Seats.WithQueueObsolete. A nil f delivers every row as
// before.
func (o *Observer) WithQueueObsolete(f func(text string) bool) {
	if o.seats == nil {
		o.seats = seat.New(seat.Config{Manager: o.manager})
	}
	o.seats.WithQueueObsolete(f)
}

// QueueNative adapts the owned client to the seat drain's native route: the same
// verified Pi binding and send as the seat route of T-460, with the delivery id
// the drain reserved. scope is the repository root, which the delivery id is
// derived from. The reservation is pure; NativeSend proves the supplied snapshot
// again before it dials.
func QueueNative(panes deliver.Panes, scope string) seat.QueueNative {
	return nativeQueue{panes: panes, scope: scope}
}

type nativeQueue struct {
	panes deliver.Panes
	scope string
}

func (n nativeQueue) Admit(ctx context.Context, pane string) (herdr.Admission, error) {
	return n.panes.Admit(ctx, pane)
}

func (n nativeQueue) NativeTarget(pane string, row int64, ps herdr.PaneSession) (string, string, string) {
	target, why := deliver.PiQueueBindingFor(ps, pane)
	if why != "" {
		return "", "", why
	}
	return target.SessionFile, deliver.PiQueueDeliveryID(n.scope, row, target.SessionFile), ""
}

func (n nativeQueue) NativeSend(ctx context.Context, pane, text, deliveryID string, ps herdr.PaneSession) seat.NativeOutcome {
	target, why := deliver.ResolvePiTarget(ctx, n.panes, ps, pane)
	if why != "" {
		return seat.NativeNotSent
	}
	err := target.Send(ctx, text, deliveryID)
	switch {
	case err == nil:
		return seat.NativeAcked
	case deliver.PiMayHaveArrived(err):
		return seat.NativeUncertain
	default:
		return seat.NativeNotSent
	}
}

// LedgerQueue adapts the ledger's pane queue to the seat observer's.
func LedgerQueue(l *ledger.Ledger) seat.PaneQueue { return ledgerQueue{l: l} }

type ledgerQueue struct{ l *ledger.Ledger }

func (q ledgerQueue) PendingPaneMessages(pane string) ([]seat.QueuedMessage, error) {
	msgs, err := q.l.PendingPaneMessages(pane)
	if err != nil {
		return nil, err
	}
	out := make([]seat.QueuedMessage, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, seat.QueuedMessage{ID: m.ID, Text: m.Text})
	}
	return out, nil
}

func (q ledgerQueue) MarkPaneMessageDelivered(id int64, now time.Time) error {
	return q.l.MarkPaneMessageDelivered(id, now)
}

// The durable record of a native attempt (T-461): the queue drain reserves the
// attempt before a byte leaves and recovers it after a restart.

func (q ledgerQueue) PaneMessageNativeClaim(id int64) (seat.NativeClaim, bool, error) {
	rec, ok, err := q.l.PaneMessageNativeClaim(id)
	if err != nil || !ok {
		return seat.NativeClaim{}, ok, err
	}
	return seat.NativeClaim{Session: rec.Session, DeliveryID: rec.DeliveryID, Sent: rec.Sent}, true, nil
}

func (q ledgerQueue) ClaimPaneMessageNative(id int64, session, deliveryID string, now time.Time) (bool, error) {
	return q.l.ClaimPaneMessageNative(id, session, deliveryID, now)
}

func (q ledgerQueue) MarkPaneMessageNativeSent(id int64, session, deliveryID string, now time.Time) error {
	return q.l.MarkPaneMessageNativeSent(id, session, deliveryID, now)
}

func (q ledgerQueue) MarkPaneMessageNativeDelivered(id int64, now time.Time) error {
	return q.l.MarkPaneMessageNativeDelivered(id, now)
}

func (q ledgerQueue) ReleasePaneMessageNative(id int64) error {
	return q.l.ReleasePaneMessageNative(id)
}

// ProcessList lists the processes of the machine through proc.List, one ps call
// on macOS and Linux and a snapshot on Windows. It is the real lister that the
// app passes to WithJobs; see seat.ProcessList.
func ProcessList(ctx context.Context) ([]proc.Proc, error) {
	return seat.ProcessList(ctx)
}

// InputClear is the input-line guard of a job notice, the default guard of
// WithJobs; see seat.InputClear.
func InputClear(screen string) bool {
	return seat.InputClear(screen)
}

// WithNotify turns on the notice of a blocked seat episode (D-75 Q2); see
// seat.Seats.WithNotify. cmd is the project's notify_cmd: empty leaves it off.
// Without it the observer behaves as before.
func (o *Observer) WithNotify(cmd string, run seat.NotifyRunner) {
	if o.seats == nil {
		o.seats = seat.New(seat.Config{Manager: o.manager})
	}
	o.seats.WithNotify(cmd, run)
}

// NotifyRun is the real notify runner that the app passes to WithNotify; see
// seat.ExecNotify.
func NotifyRun(ctx context.Context, argv []string, env []string) error {
	return seat.ExecNotify(ctx, argv, env)
}

// WithOdd turns on the notice of a seat's odd output and the guarded Escape that
// may follow it (DEGEN1c2); see seat.Seats.WithOdd. panes is the owned client, a
// nil guard is InputClear, and dryRun passes the watchdog's dry-run marker to the
// seat observer, so a dry-run watchdog writes its rows marked and sends no key.
func (o *Observer) WithOdd(panes seat.OddPanes, guard seat.InputGuard, dryRun bool) {
	if o.seats == nil {
		o.seats = seat.New(seat.Config{Manager: o.manager})
	}
	marker := ""
	if dryRun {
		marker = watchdog.DryRunMarker
	}
	o.seats.WithOdd(panes, guard, marker)
}

// WithAPIErrorNudge turns on the nudge of a transient seat API error and the one
// desktop notification of a record (D-2289); see seat.Seats.WithAPIErrorNudge.
// panes is the owned client, a nil guard is InputClear, and dryRun passes the
// watchdog's dry-run marker, so the nudge types nothing and writes one marked
// row instead. The notification delay is this observer's stall bound.
func (o *Observer) WithAPIErrorNudge(panes seat.APIErrorNudgePanes, guard seat.InputGuard, dryRun bool) {
	if o.seats == nil {
		o.seats = seat.New(seat.Config{Manager: o.manager})
	}
	marker := ""
	if dryRun {
		marker = watchdog.DryRunMarker
	}
	o.seats.WithAPIErrorNudge(panes, guard, marker, o.stallAfter)
}
