package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// SettingState is one setting as a reader saw it: its value and whether it is
// set at all.
type SettingState struct {
	Key   string
	Value string
	Set   bool
}

// SetSettingsIfUnchanged stores the pairs of set in one write transaction when
// every setting of want still has the state it describes. Otherwise it stores
// nothing and returns, with ok false, the first setting of want as it is now.
// The write lock is taken before the read (BEGIN IMMEDIATE), so no other writer
// comes between the check and the store.
func (l *Ledger) SetSettingsIfUnchanged(want []SettingState, set map[string]string) (now SettingState, ok bool, err error) {
	for k := range set {
		if k == "" {
			return SettingState{}, false, errors.New("set settings: key is empty")
		}
	}
	ctx := context.Background()
	conn, err := l.db.Conn(ctx)
	if err != nil {
		return SettingState{}, false, fmt.Errorf("set settings: %w", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return SettingState{}, false, fmt.Errorf("set settings: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	for _, w := range want {
		cur := SettingState{Key: w.Key}
		err := conn.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", w.Key).Scan(&cur.Value)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return SettingState{}, false, fmt.Errorf("set settings: %w", err)
		default:
			cur.Set = true
		}
		if cur != w {
			return cur, false, nil
		}
	}
	for k, v := range set {
		if _, err := conn.ExecContext(ctx, "INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)", k, v); err != nil {
			return SettingState{}, false, fmt.Errorf("set settings: %w", err)
		}
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return SettingState{}, false, fmt.Errorf("set settings: %w", err)
	}
	committed = true
	return SettingState{}, true, nil
}
