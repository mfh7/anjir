package architect

import (
	"context"
	"strconv"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	// PaneKey is the ledger setting that names the architect pane.
	PaneKey = "architect.pane"
	// CursorKey is the ledger setting that holds the id of the last event fed.
	CursorKey = "architect.cursor"
	claimKey  = "architect.feed"
	claimTTL  = 10 * time.Second
)

// Ledger is the ledger interface the feed uses.
type Ledger interface {
	Setting(key string) (value string, ok bool, err error)
	SetSetting(key, value string) error
	Claim(key, owner string, ttl time.Duration) (bool, error)
	ReleaseClaim(key, owner string) (bool, error)
	MaxEventID() (int64, error)
	EventsSince(cursor int64, limit int) ([]ledger.Event, error)
	DeleteSetting(key string) error
	RenewClaim(key, owner string, ttl time.Duration) (bool, error)
	Tasks() ([]ledger.Task, error)
	LastEvent(task, kind string) (line string, ok bool, err error)
	AddEvent(task, kind, line string) error
}

// Feed sends the architect pane one summary per ended ticket and nothing for
// an event as itself (D-145). It returns how many summaries were sent.
//
//  1. architect.pane empty or absent: return 0, nil.
//  2. Claim "architect.feed" for owner (10s); not won: return 0, nil. The
//     claim is released on return.
//  3. The cursor architect.cursor must be a number when present; a bad one is
//     an error. Events are skipped, never sent: the cursor only moves to the
//     newest event id, and only after the summaries of this pass had no error.
//     An absent cursor is set to MaxEventID (no replay).
//  4. sendSummaries sends the summary of every task that ended and has no
//     marker (see architect_summary.go).
//
// A failed send returns the error and leaves the cursor where it was.
func Feed(ctx context.Context, send Notifier, l Ledger, owner string) (int, error) {
	pane, ok, err := l.Setting(PaneKey)
	if err != nil || !ok || pane == "" {
		return 0, err
	}

	won, err := l.Claim(claimKey, owner, claimTTL)
	if err != nil || !won {
		return 0, err
	}
	defer func() { _, _ = l.ReleaseClaim(claimKey, owner) }()

	cursorStr, haveCursor, err := l.Setting(CursorKey)
	if err != nil {
		return 0, err
	}
	var cursor int64
	if haveCursor {
		if cursor, err = strconv.ParseInt(cursorStr, 10, 64); err != nil {
			return 0, err
		}
	}

	count, err := sendSummaries(ctx, send, l, pane, owner)
	if err != nil {
		return count, err
	}

	if !haveCursor {
		maxID, err := l.MaxEventID()
		if err != nil {
			return count, err
		}
		return count, l.SetSetting(CursorKey, strconv.FormatInt(maxID, 10))
	}
	events, err := l.EventsSince(cursor, 100)
	if err != nil || len(events) == 0 {
		return count, err
	}
	return count, l.SetSetting(CursorKey, strconv.FormatInt(events[len(events)-1].ID, 10))
}
