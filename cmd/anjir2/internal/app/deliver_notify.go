package app

import (
	"context"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/architect"
	"github.com/mfh7/anjir/v2/internal/deliver"
)

// seatNotifier sends a message to a seat through deliver.Deliver. It is the
// architect.Notifier the event feed and the open-decision notice use, so each
// message is one delivery: the seat's socket when it is provably the seat's,
// otherwise an inbox file and one pointer line.
type seatNotifier struct {
	repo     string
	seat     string
	panes    deliver.Panes
	settings deliver.Settings
}

var _ architect.Notifier = seatNotifier{}

// Notify delivers text to pane, which the caller read from the seat's pane
// setting. The error of Deliver is returned as it is, so a timeout still
// satisfies errors.Is(err, context.DeadlineExceeded).
func (n seatNotifier) Notify(ctx context.Context, pane, text string) error {
	inbox, err := inboxDir(n.repo)
	if err != nil {
		return err
	}
	t, err := deliver.TargetFor(n.settings, n.repo, n.seat, pane, inbox, time.Now())
	if err != nil {
		return err
	}
	_, err = deliver.Deliver(ctx, n.panes, t, "", text)
	return err
}

// seatNotifiers sends to whichever seat each call names, through the same
// seatNotifier path. It is the refresher's notifier.
type seatNotifiers struct {
	repo     string
	panes    deliver.Panes
	settings deliver.Settings
}

// Notify takes the seat from each call, so one value serves both seats.
func (n seatNotifiers) Notify(ctx context.Context, seat, pane, text string) error {
	return seatNotifier{repo: n.repo, seat: seat, panes: n.panes, settings: n.settings}.Notify(ctx, pane, text)
}

// architectSender is the sender of the architect pane: messages go through
// deliver. settings is the ledger the socket settings are read from.
func architectSender(repo string, panes deliver.Panes, settings deliver.Settings) architect.Notifier {
	return seatNotifier{repo: repo, seat: "architect", panes: panes, settings: settings}
}
