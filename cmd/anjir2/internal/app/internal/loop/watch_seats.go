package loop

import (
	"context"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/seat"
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

// ProcessList lists the processes of the machine with one ps call. It is the
// real lister that the app passes to WithJobs; see seat.ProcessList.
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
