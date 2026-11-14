package ledger

import (
	"errors"
	"fmt"
	"time"
)

// maxPaneMessageRunes is the longest text a queued message keeps.
const maxPaneMessageRunes = 4000

// PaneMessage is one message that waits for a seat pane (table pane_queue).
type PaneMessage struct {
	ID       int64
	Pane     string
	Seat     string
	Text     string
	QueuedAt time.Time
}

// EnqueuePaneMessage stores a message for a pane that could not take it. The
// text is cut to 4000 runes with a trailing "…" when longer. An empty pane or
// an empty text is an error.
func (l *Ledger) EnqueuePaneMessage(pane, seat, text string, now time.Time) error {
	if pane == "" {
		return errors.New("enqueue pane message: empty pane")
	}
	if text == "" {
		return errors.New("enqueue pane message: empty text")
	}
	if r := []rune(text); len(r) > maxPaneMessageRunes {
		text = string(r[:maxPaneMessageRunes]) + "…"
	}
	err := retryBusy(func() error {
		_, err := l.db.Exec(
			`INSERT INTO pane_queue (pane, seat, text, queued_at) VALUES (?, ?, ?, ?)`,
			pane, seat, text, now.UTC().Format(time.RFC3339Nano))
		return err
	})
	if err != nil {
		return fmt.Errorf("enqueue pane message: %w", err)
	}
	return nil
}

// PendingPaneMessages returns the messages of pane not yet delivered, oldest
// first. A ledger from before the queue lists none.
func (l *Ledger) PendingPaneMessages(pane string) ([]PaneMessage, error) {
	if l.noPaneQueue {
		return []PaneMessage{}, nil
	}
	rows, err := l.db.Query(
		`SELECT id, pane, seat, text, queued_at FROM pane_queue WHERE pane = ? AND delivered_at IS NULL ORDER BY id ASC`, pane)
	if err != nil {
		return nil, fmt.Errorf("query pane queue: %w", err)
	}
	defer rows.Close()
	msgs := []PaneMessage{}
	for rows.Next() {
		var m PaneMessage
		var at string
		if err := rows.Scan(&m.ID, &m.Pane, &m.Seat, &m.Text, &at); err != nil {
			return nil, fmt.Errorf("scan pane message: %w", err)
		}
		if m.QueuedAt, err = time.Parse(time.RFC3339Nano, at); err != nil {
			return nil, fmt.Errorf("pane message %d time %q: %w", m.ID, at, err)
		}
		msgs = append(msgs, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pane queue: %w", err)
	}
	return msgs, nil
}

// MarkPaneMessageDelivered records that message id was delivered. It is an
// error when the id is unknown or already delivered; the first delivery time is
// never changed.
func (l *Ledger) MarkPaneMessageDelivered(id int64, now time.Time) error {
	var res int64
	err := retryBusy(func() error {
		r, err := l.db.Exec(
			`UPDATE pane_queue SET delivered_at = ? WHERE id = ? AND delivered_at IS NULL`,
			now.UTC().Format(time.RFC3339Nano), id)
		if err != nil {
			return err
		}
		res, err = r.RowsAffected()
		return err
	})
	if err != nil {
		return fmt.Errorf("mark pane message delivered: %w", err)
	}
	if res == 0 {
		return fmt.Errorf("mark pane message delivered: no pending message %d", id)
	}
	return nil
}

// PendingPaneCount returns how many messages of pane wait.
func (l *Ledger) PendingPaneCount(pane string) (int, error) {
	if l.noPaneQueue {
		return 0, nil
	}
	var n int
	if err := l.db.QueryRow(
		`SELECT COUNT(*) FROM pane_queue WHERE pane = ? AND delivered_at IS NULL`, pane).Scan(&n); err != nil {
		return 0, fmt.Errorf("count pane queue: %w", err)
	}
	return n, nil
}
