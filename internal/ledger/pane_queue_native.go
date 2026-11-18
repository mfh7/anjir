package ledger

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// The durable record of one native attempt on a queued message (T-461), in the
// settings table under a key scoped to this queue. The drain reserves the
// attempt before any byte leaves, so a crash leaves an honest record of an
// unknown outcome instead of a message that looks unsent.
//
// A record that is not Sent is an attempt whose outcome is unknown: the frame
// may have reached the Pi session, so the message is never sent again
// automatically. A record that is Sent is an attempt the receiver acked whose
// mark did not land: the mark is retried from the record, and the message is
// never sent again either.

// paneNativeKeyPrefix names the settings key of one native attempt.
const paneNativeKeyPrefix = "pane_queue.native."

// PaneMessageNative is the durable record of one native attempt on a queued
// message: the Pi session it was addressed to, the delivery id it carried, and
// whether the receiver acked it.
type PaneMessageNative struct {
	Session    string
	DeliveryID string
	Sent       bool
}

// paneNativeRecord is the stored form of one native attempt. At is diagnostic
// only: it dates the attempt for an operator reading the settings row.
type paneNativeRecord struct {
	Session    string `json:"session"`
	DeliveryID string `json:"delivery_id"`
	Sent       bool   `json:"sent"`
	At         string `json:"at"`
}

// paneNativeKey is the settings key of the native attempt on message id.
func paneNativeKey(id int64) string {
	return paneNativeKeyPrefix + fmt.Sprint(id)
}

// PaneMessageNativeClaim returns the record of message id, if any. A record
// that cannot be read is an error: the caller must not treat an unreadable
// attempt as absent and send the message again.
func (l *Ledger) PaneMessageNativeClaim(id int64) (PaneMessageNative, bool, error) {
	if id <= 0 {
		return PaneMessageNative{}, false, errors.New("pane message native record: empty id")
	}
	value, ok, err := l.Setting(paneNativeKey(id))
	if err != nil || !ok {
		return PaneMessageNative{}, false, err
	}
	var rec paneNativeRecord
	if err := json.Unmarshal([]byte(value), &rec); err != nil {
		return PaneMessageNative{}, false, fmt.Errorf("pane message %d native record: %w", id, err)
	}
	return PaneMessageNative{Session: rec.Session, DeliveryID: rec.DeliveryID, Sent: rec.Sent}, true, nil
}

// ClaimPaneMessageNative reserves the native attempt of message id for session
// with deliveryID, before any byte is sent. It writes nothing when a record
// already exists, so a second attempt can never overwrite the first: it returns
// false then. The record is durable, so a crash between the reservation and the
// send leaves an attempt whose outcome is unknown, and the message is not sent
// again automatically.
func (l *Ledger) ClaimPaneMessageNative(id int64, session, deliveryID string, now time.Time) (bool, error) {
	if id <= 0 || session == "" || deliveryID == "" {
		return false, errors.New("claim pane message native: empty id, session or delivery id")
	}
	value, err := json.Marshal(paneNativeRecord{
		Session:    session,
		DeliveryID: deliveryID,
		At:         now.UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return false, fmt.Errorf("claim pane message native: %w", err)
	}
	var res int64
	err = retryBusy(func() error {
		r, err := l.db.Exec(
			`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO NOTHING`,
			paneNativeKey(id), string(value))
		if err != nil {
			return err
		}
		res, err = r.RowsAffected()
		return err
	})
	if err != nil {
		return false, fmt.Errorf("claim pane message native: %w", err)
	}
	return res > 0, nil
}

// MarkPaneMessageNativeSent records that the receiver acked the attempt of
// message id. It is an error when no record exists, so a mark can never invent
// an attempt.
func (l *Ledger) MarkPaneMessageNativeSent(id int64, session, deliveryID string, now time.Time) error {
	if id <= 0 || session == "" || deliveryID == "" {
		return errors.New("mark pane message native sent: empty id, session or delivery id")
	}
	value, err := json.Marshal(paneNativeRecord{
		Session:    session,
		DeliveryID: deliveryID,
		Sent:       true,
		At:         now.UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return fmt.Errorf("mark pane message native sent: %w", err)
	}
	var res int64
	err = retryBusy(func() error {
		r, err := l.db.Exec(`UPDATE settings SET value = ? WHERE key = ?`, string(value), paneNativeKey(id))
		if err != nil {
			return err
		}
		res, err = r.RowsAffected()
		return err
	})
	if err != nil {
		return fmt.Errorf("mark pane message native sent: %w", err)
	}
	if res == 0 {
		return fmt.Errorf("mark pane message native sent: no record for message %d", id)
	}
	return nil
}

// MarkPaneMessageNativeDelivered marks message id delivered and drops its
// native record in one transaction, so a crash cannot leave one without the
// other. It is an error when the message is not pending.
func (l *Ledger) MarkPaneMessageNativeDelivered(id int64, now time.Time) error {
	if id <= 0 {
		return errors.New("mark pane message native delivered: empty id")
	}
	tx, err := l.db.Begin()
	if err != nil {
		return fmt.Errorf("mark pane message native delivered: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.Exec(
		`UPDATE pane_queue SET delivered_at = ? WHERE id = ? AND delivered_at IS NULL`,
		now.UTC().Format(time.RFC3339Nano), id)
	if err != nil {
		return fmt.Errorf("mark pane message native delivered: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("mark pane message native delivered: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("mark pane message native delivered: no pending message %d", id)
	}
	if _, err := tx.Exec("DELETE FROM settings WHERE key = ?", paneNativeKey(id)); err != nil {
		return fmt.Errorf("mark pane message native delivered: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("mark pane message native delivered: %w", err)
	}
	return nil
}

// ReleasePaneMessageNative drops the record of message id. It is not an error
// when there is none: a safe pre-send failure releases the reservation it made.
func (l *Ledger) ReleasePaneMessageNative(id int64) error {
	if id <= 0 {
		return errors.New("release pane message native: empty id")
	}
	if err := l.DeleteSetting(paneNativeKey(id)); err != nil {
		return fmt.Errorf("release pane message %d native record: %w", id, err)
	}
	return nil
}
