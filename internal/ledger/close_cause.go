package ledger

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// CloseStoppedWithCause closes a stopped task and records its cause in one
// transaction, with the reason truncated to 200 runes as CloseTask does.
func (l *Ledger) CloseStoppedWithCause(id, cause, reason string) error {
	if cause == "" {
		return fmt.Errorf("close: cause is empty")
	}
	if reason == "" {
		return fmt.Errorf("close: reason is empty")
	}
	runes := []rune(reason)
	if len(runes) > 200 {
		reason = string(runes[:200])
	}

	tx, err := l.db.Begin()
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := tx.Exec(
		"UPDATE tasks SET status = 'closed', finished_at = ? WHERE id = ? AND status = 'stopped'",
		now, id,
	)
	if err != nil {
		return fmt.Errorf("update task status: %w", err)
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("read the updated rows: %w", err)
	}
	if changed != 1 {
		var status string
		err := tx.QueryRow("SELECT status FROM tasks WHERE id = ?", id).Scan(&status)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("close: task %q not found", id)
		}
		if err != nil {
			return fmt.Errorf("query task: %w", err)
		}
		return fmt.Errorf("close: cannot close task with status %q", status)
	}
	if _, err := tx.Exec(
		"INSERT INTO events (task, time, kind, line) VALUES (?, ?, 'cause', ?)",
		id, now, cause,
	); err != nil {
		return fmt.Errorf("insert cause event: %w", err)
	}
	if _, err := tx.Exec(
		"INSERT INTO events (task, time, kind, line) VALUES (?, ?, 'close', ?)",
		id, now, reason,
	); err != nil {
		return fmt.Errorf("insert close event: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}
