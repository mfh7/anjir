package ledger

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// maxPaneMessageRunes is the longest text a queued message keeps.
const maxPaneMessageRunes = 4000

// paneRetiredKeyPrefix names the settings key of one retirement.
const paneRetiredKeyPrefix = "pane_queue.retired."

// notRetired is the filter that keeps a retired message out of the pending
// reads: a message with a retirement record is not pending.
const notRetired = " AND NOT EXISTS (SELECT 1 FROM settings WHERE key = '" +
	paneRetiredKeyPrefix + "' || pane_queue.id)"

// The states a queued row reads in.
const (
	paneStatePending   = "pending"
	paneStateRetired   = "retired"
	paneStateDelivered = "delivered"
)

// PaneMessage is one message that waits for a seat pane (table pane_queue).
type PaneMessage struct {
	ID       int64
	Pane     string
	Seat     string
	Text     string
	QueuedAt time.Time
}

// PaneRow is one row of pane_queue with its state: "pending", "retired" or
// "delivered".
type PaneRow struct {
	PaneMessage
	State string
}

// paneRetiredRecord is the stored form of one retirement: when it was retired,
// why the message was not sent, and the decision that allowed it.
type paneRetiredRecord struct {
	At       string `json:"at"`
	Reason   string `json:"reason"`
	Decision string `json:"decision"`
}

// paneRetiredKey is the settings key of the retirement of message id.
func paneRetiredKey(id int64) string {
	return paneRetiredKeyPrefix + fmt.Sprint(id)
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
		`SELECT id, pane, seat, text, queued_at FROM pane_queue WHERE pane = ? AND delivered_at IS NULL`+notRetired+` ORDER BY id ASC`, pane)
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
		`SELECT COUNT(*) FROM pane_queue WHERE pane = ? AND delivered_at IS NULL`+notRetired, pane).Scan(&n); err != nil {
		return 0, fmt.Errorf("count pane queue: %w", err)
	}
	return n, nil
}

// RetirePaneMessages retires the queued messages with from <= id <= to: each
// keeps its row but stops being pending, so the watchdog never delivers it. A
// delivered row stays "delivered" whatever its record says. Without dryRun it
// writes a settings record (time, reason, decision) per pending row, never
// overwriting one; the count is the records this call inserted.
func (l *Ledger) RetirePaneMessages(from, to int64, reason, decision string, now time.Time, dryRun bool) ([]PaneRow, int, error) {
	if from < 1 {
		return nil, 0, fmt.Errorf("retire pane messages: from %d is below 1", from)
	}
	if to < from {
		return nil, 0, fmt.Errorf("retire pane messages: to %d is below from %d", to, from)
	}
	if reason == "" {
		return nil, 0, errors.New("retire pane messages: empty reason")
	}
	if decision == "" {
		return nil, 0, errors.New("retire pane messages: empty decision")
	}
	var out []PaneRow
	var n int
	err := retryBusy(func() error {
		var err error
		out, n, err = l.retirePaneRange(from, to, reason, decision, now, dryRun)
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	return out, n, nil
}

// retirePaneRange reads one range and, unless dryRun, writes its records in one transaction.
func (l *Ledger) retirePaneRange(from, to int64, reason, decision string, now time.Time, dryRun bool) ([]PaneRow, int, error) {
	tx, err := l.db.Begin()
	if err != nil {
		return nil, 0, fmt.Errorf("retire pane messages: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	out, err := paneRowsInRange(tx, from, to)
	if err != nil {
		return nil, 0, err
	}
	if dryRun {
		return out, 0, nil
	}
	value, err := json.Marshal(paneRetiredRecord{
		At:       now.UTC().Format(time.RFC3339Nano),
		Reason:   reason,
		Decision: decision,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("retire pane messages: %w", err)
	}
	inserted := 0
	for i := range out {
		if out[i].State != paneStatePending {
			continue
		}
		// DO NOTHING keeps a record that is already there: the first
		// retirement of a row stands.
		res, err := tx.Exec(
			`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO NOTHING`,
			paneRetiredKey(out[i].ID), string(value))
		if err != nil {
			return nil, 0, fmt.Errorf("retire pane message %d: %w", out[i].ID, err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return nil, 0, fmt.Errorf("retire pane message %d: %w", out[i].ID, err)
		}
		inserted += int(affected)
		out[i].State = paneStateRetired
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, fmt.Errorf("retire pane messages: commit: %w", err)
	}
	return out, inserted, nil
}

// paneRowsInRange returns the rows of from..to with their state, oldest first.
func paneRowsInRange(tx *sql.Tx, from, to int64) ([]PaneRow, error) {
	rows, err := tx.Query(
		`SELECT q.id, q.pane, q.seat, q.text, q.queued_at,
		        q.delivered_at IS NOT NULL,
		        EXISTS (SELECT 1 FROM settings WHERE key = ? || q.id)
		 FROM pane_queue AS q WHERE q.id >= ? AND q.id <= ? ORDER BY q.id ASC`,
		paneRetiredKeyPrefix, from, to)
	if err != nil {
		return nil, fmt.Errorf("retire pane messages: query: %w", err)
	}
	defer rows.Close()
	out := []PaneRow{}
	for rows.Next() {
		var r PaneRow
		var at string
		var delivered, retired bool
		if err := rows.Scan(&r.ID, &r.Pane, &r.Seat, &r.Text, &at, &delivered, &retired); err != nil {
			return nil, fmt.Errorf("retire pane messages: scan: %w", err)
		}
		if r.QueuedAt, err = time.Parse(time.RFC3339Nano, at); err != nil {
			return nil, fmt.Errorf("pane message %d time %q: %w", r.ID, at, err)
		}
		switch {
		case delivered:
			r.State = paneStateDelivered
		case retired:
			r.State = paneStateRetired
		default:
			r.State = paneStatePending
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("retire pane messages: iterate: %w", err)
	}
	return out, nil
}
