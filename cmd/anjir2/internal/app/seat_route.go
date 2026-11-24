package app

import (
	"context"
	"fmt"

	"github.com/mfh7/anjir/v2/internal/deliver"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// seatRoute is the native route of a seat pane: the pane's Pi session socket
// when the pane is a Pi target this process may reach. queuedClient wires it
// into the owned herdr client, so a task result or a watchdog nudge reaches the
// manager or the architect without a line typed into the pane.
//
// The route runs after the client's ownership check and after the hold and
// queue rules let a line through, and before the input-line guard: a native
// send types nothing, so a draft or a screen the guard cannot read is no reason
// to hold it. It is called for a seat pane only, never for a worker. When it
// declines, the client's own metadata read queues a Pi line instead of typing
// it.
func (a *App) seatRoute(panes deliver.Panes) herdr.SeatRoute {
	return func(ctx context.Context, pane, text string) bool {
		sent, err := deliver.PiNative(ctx, panes, pane, text)
		if err != nil {
			// The bytes may already be in the session. A second attempt could
			// deliver the message twice, so the attempt counts as spent: the
			// caller types nothing and the watchdog keeps its row instead of
			// reissuing the nudge on the next tick.
			fmt.Fprintf(a.stderr(), "anjir2: native delivery to %s is unconfirmed: %v\n", pane, err)
			return true
		}
		return sent
	}
}
