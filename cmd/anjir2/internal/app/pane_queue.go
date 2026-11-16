package app

import (
	"errors"
	"time"
)

// ledgerPaneQueue is the herdr.PaneQueue of a repository, backed by its
// ledger. Reads open the ledger read-only and never create it; only Enqueue
// opens it for writing, for the one write. A missing ledger means no queue.
type ledgerPaneQueue struct{ repo string }

// Pending counts the messages that wait for pane; a missing ledger has none.
func (q ledgerPaneQueue) Pending(pane string) (int, error) {
	l, err := openTurnLedger(q.repo)
	if err != nil || l == nil {
		return 0, err
	}
	defer l.Close()
	return l.PendingPaneCount(pane)
}

// Enqueue stores the message. Without a ledger it fails, so the caller returns
// the original error and nothing is lost silently.
func (q ledgerPaneQueue) Enqueue(pane, seat, text string) error {
	if l, err := openTurnLedger(q.repo); err != nil {
		return err
	} else if l == nil {
		return errNoLedger
	} else {
		l.Close()
	}
	l, err := ledgerFor(q.repo)
	if err != nil {
		return err
	}
	defer l.Close()
	return l.EnqueuePaneMessage(pane, seat, text, time.Now())
}

// seatOf maps a pane to "manager" or "architect" by the ledger settings
// manager.pane and architect.pane, read-only; anything else is "".
func (q ledgerPaneQueue) seatOf(pane string) string {
	if pane == "" {
		return ""
	}
	l, err := openTurnLedger(q.repo)
	if err != nil || l == nil {
		return ""
	}
	defer l.Close()
	for _, s := range []struct{ key, seat string }{{managerPaneKey, "manager"}, {architectPaneKey, "architect"}} {
		if v, ok, err := l.Setting(s.key); err == nil && ok && v == pane {
			return s.seat
		}
	}
	return ""
}

// errNoLedger is the Enqueue error when the repository has no ledger.
var errNoLedger = errors.New("no ledger to queue the message in")
