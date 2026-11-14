package ledger

import (
	"fmt"
	"strings"
)

// Settings returns the values of keys in one query, so the values are one
// snapshot: a writer that replaces several settings in one transaction
// (ReplaceSettings) is seen wholly or not at all. A key that is not set is
// missing from the map.
func (l *Ledger) Settings(keys ...string) (map[string]string, error) {
	out := map[string]string{}
	if len(keys) == 0 {
		return out, nil
	}
	args := make([]any, len(keys))
	for i, k := range keys {
		args[i] = k
	}
	rows, err := l.db.Query("SELECT key, value FROM settings WHERE key IN ("+strings.TrimSuffix(strings.Repeat("?,", len(keys)), ",")+")", args...)
	if err != nil {
		return nil, fmt.Errorf("get settings: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, fmt.Errorf("get settings: %w", err)
		}
		out[k] = v
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get settings: %w", err)
	}
	return out, nil
}

// ReplaceSettings deletes the keys of del and stores the pairs of set in one
// transaction: either every change is made or none is.
func (l *Ledger) ReplaceSettings(set map[string]string, del []string) error {
	tx, err := l.db.Begin()
	if err != nil {
		return fmt.Errorf("replace settings: %w", err)
	}
	defer tx.Rollback()
	for _, k := range del {
		if k == "" {
			return fmt.Errorf("replace settings: key is empty")
		}
		if _, err := tx.Exec("DELETE FROM settings WHERE key = ?", k); err != nil {
			return fmt.Errorf("replace settings: %w", err)
		}
	}
	for k, v := range set {
		if _, err := tx.Exec("INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)", k, v); err != nil {
			return fmt.Errorf("replace settings: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("replace settings: %w", err)
	}
	return nil
}
