package rules

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"time"
)

// openHistory opens the user ledger for a direct insert. The ledger package
// registers the sqlite driver and creates the schema. AddDecision caps an
// answer at 2000 runes, which would cut the user's words, so the rule history
// inserts the full state itself.
func openHistory(dbPath string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", dbPath+"?_busy_timeout=5000")
	if err != nil {
		return nil, fmt.Errorf("open history: %w", err)
	}
	return db, nil
}

// insertHistory writes one decisions row and returns its id.
func insertHistory(db *sql.DB, question, answer string) (int64, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var id int64
	err := retryHistoryBusy(func() error {
		return db.QueryRow(
			`INSERT INTO decisions (time, question, answer, decided_by, why) VALUES (?, ?, ?, 'user', '') RETURNING id`,
			now, question, answer,
		).Scan(&id)
	})
	if err != nil {
		return 0, fmt.Errorf("insert history: %w", err)
	}
	return id, nil
}

// insertHistoryFile writes one row through its own connection.
func insertHistoryFile(dbPath, question, answer string) (int64, error) {
	db, err := openHistory(dbPath)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	row, err := insertHistory(db, question, answer)
	if err == nil {
		secureHistoryFiles(dbPath)
	}
	return row, err
}

// retryHistoryBusy runs f again for up to about three seconds while it fails
// with a busy or locked error.
func retryHistoryBusy(f func() error) error {
	var err error
	for range 120 {
		if err = f(); err == nil || !historyBusy(err) {
			return err
		}
		time.Sleep(25 * time.Millisecond)
	}
	return err
}

func historyBusy(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "SQLITE_BUSY") || strings.Contains(msg, "database is locked")
}

// secureHistoryFiles keeps the history and its WAL files private. The
// directory is already 0700; this is the second layer.
func secureHistoryFiles(dbPath string) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Chmod(dbPath+suffix, 0o600)
	}
}
