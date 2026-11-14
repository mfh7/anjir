package architect

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
)

const downKey = "architect.down"

// Notifier sends notices to the manager pane.
type Notifier interface {
	Notify(ctx context.Context, pane, text string) error
}

// UserNotifier shows desktop notifications to the user.
type UserNotifier interface {
	ShowNotification(ctx context.Context, title, body string) error
}

// Liveness checks whether a pane is alive.
type Liveness interface {
	PaneAlive(ctx context.Context, pane string) bool
}

// Watcher watches the architect pane and feeds it events.
type Watcher struct {
	ledger       Ledger
	liveness     Liveness
	notifier     Notifier
	userNotifier UserNotifier
	manager      string   // manager pane id, may be empty
	feedSender   Notifier // sends the feed's summaries; nil means notifier
	feed         func(ctx context.Context, send Notifier, l Ledger, owner string) (int, error)
}

// NewWatcher returns the watcher of the architect pane. The ledger holds the
// settings and the events, liveness tells whether a pane holds an agent,
// notifier sends the notice to the manager pane and userNotifier shows the
// desktop notice. manager is the manager pane id, or empty when there is none.
func NewWatcher(l Ledger, liveness Liveness, notifier Notifier, userNotifier UserNotifier, manager string) *Watcher {
	return &Watcher{
		ledger:       l,
		liveness:     liveness,
		notifier:     notifier,
		userNotifier: userNotifier,
		manager:      manager,
		feed:         Feed,
	}
}

// WithFeedSender sets the sender of the feed's summaries, so they can take a
// path other than the manager notice's. Without it the feed sends through the
// notifier. It returns w.
func (w *Watcher) WithFeedSender(s Notifier) *Watcher {
	w.feedSender = s
	return w
}

// Tick checks the architect pane liveness and feeds events.
// (a) read architect.pane; unset: return nil.
// (b) alive := PaneAlive(pane) (the pane exists and holds an agent).
// (c) if not alive: read the setting architect.down; when it is not equal to
// the pane id, send the manager pane ONE notice with exactly this text, then
// store the pane id in architect.down:
// "anjir2: the architect pane <id> is gone or holds no agent; start the architect session in it, or run `anjir2 set architect.pane <id>` with the right pane id"
// (when there is no manager pane, only store the setting and return an error "no manager pane to tell");
// the feed is skipped while the pane is down; return nil.
// (d) if alive and architect.down is not empty: set architect.down to ""
// (so a later outage is told again).
// (e) alive: call Feed(ctx, sender, l, "watchdog:<pid>").
func (w *Watcher) Tick(ctx context.Context) error {
	pane, ok, err := w.ledger.Setting(PaneKey)
	if err != nil || !ok || pane == "" {
		return nil
	}

	alive := w.liveness.PaneAlive(ctx, pane)

	downPane, downSet, err := w.ledger.Setting(downKey)
	if err != nil {
		return err
	}

	if !alive {
		// Pane is down. Send one notice if we haven't already.
		if !downSet || downPane != pane {
			text := fmt.Sprintf("anjir2: the architect pane %s is gone or holds no agent; start the architect session in it, or run `anjir2 set architect.pane %s` with the right pane id", pane, pane)

			// Send to manager if available
			var managerErr error
			if w.manager == "" {
				managerErr = fmt.Errorf("no manager pane to tell")
			} else {
				managerErr = w.notifier.Notify(ctx, w.manager, text)
			}

			// Send desktop notification
			// A missing user notifier is a failed notification, not a success.
			var notifyErr error
			if w.userNotifier == nil {
				notifyErr = errors.New("no user notifier")
			} else {
				notifyErr = w.userNotifier.ShowNotification(ctx, "anjir2: architect pane is down", text)
			}

			// architect.down is set when at least one of the two reached the user
			if managerErr == nil || notifyErr == nil {
				if err := w.ledger.SetSetting(downKey, pane); err != nil {
					return err
				}
			}

			// Return error only when BOTH fail
			if managerErr != nil && notifyErr != nil {
				return fmt.Errorf("manager notice: %w; notification: %w", managerErr, notifyErr)
			}

			// No error when at least one succeeded
		}
		// Skip feed while pane is down.
		return nil
	}

	// Pane is alive. Clear architect.down if it was set.
	if downSet && downPane != "" {
		if err := w.ledger.SetSetting(downKey, ""); err != nil {
			return err
		}
	}

	// Feed events.
	owner := "watchdog:" + strconv.Itoa(os.Getpid())
	send := w.feedSender
	if send == nil {
		send = w.notifier
	}
	_, err = w.feed(ctx, send, w.ledger, owner)
	return err
}
