package ledger

import (
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
)

// openExisting opens an existing ledger file for writing (SQLite mode=rw): a
// missing file is an error and is never created, and no migration runs, so a
// ledger removed while a command ran stays removed.
func openExisting(path string) (*sql.DB, error) {
	if err := guardPath(path); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dsn := (&url.URL{Scheme: "file", Path: abs, RawQuery: "mode=rw&_busy_timeout=5000"}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// MarkSetting sets key to value in the existing ledger at path. A missing
// ledger is an error; nothing is created.
func MarkSetting(path, key, value string) error {
	db, err := openExisting(path)
	if err != nil {
		return fmt.Errorf("mark setting: %w", err)
	}
	defer db.Close()
	if _, err := db.Exec("INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)", key, value); err != nil {
		return fmt.Errorf("mark setting: %w", err)
	}
	return nil
}

// UnmarkSetting deletes key from the existing ledger at path only where it
// still holds value, in one statement, so a value another process wrote since
// stays. It reports whether a row was deleted. A missing ledger is an error;
// nothing is created.
func UnmarkSetting(path, key, value string) (bool, error) {
	db, err := openExisting(path)
	if err != nil {
		return false, fmt.Errorf("unmark setting: %w", err)
	}
	defer db.Close()
	res, err := db.Exec("DELETE FROM settings WHERE key = ? AND value = ?", key, value)
	if err != nil {
		return false, fmt.Errorf("unmark setting: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("unmark setting: %w", err)
	}
	return n > 0, nil
}
