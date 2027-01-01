package ledger

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
)

// Column lists for tasks. diffstat came in schema v2; a read-only ledger that
// is still at v1 has no such column, so its reads select an empty string.
const (
	taskColumns = "id, title, tier, status, branch, created_at, finished_at, COALESCE(diffstat, ''), COALESCE(decision, 0)"
	// taskColumnsNoDecision is a ledger at schema v2 to v7: no decision column.
	taskColumnsNoDecision = "id, title, tier, status, branch, created_at, finished_at, COALESCE(diffstat, ''), 0"
	taskColumnsNoStats    = "id, title, tier, status, branch, created_at, finished_at, '', 0"
)

// taskSelect returns the task column list this ledger can read.
func (l *Ledger) taskSelect() string {
	switch {
	case l.noDiffstat:
		// v1 has neither diffstat nor decision.
		return taskColumnsNoStats
	case l.noTaskDecision:
		return taskColumnsNoDecision
	}
	return taskColumns
}

// Column lists for runs. actor came in schema v3; a read-only ledger that is
// still at v1 or v2 has no such column, so its reads select NULL.
const (
	runColumns        = "id, task, role, harness, model, pane, status, started_at, ended_at, reason, actor, origin"
	runColumnsNoActor = "id, task, role, harness, model, pane, status, started_at, ended_at, reason, NULL, origin"
	// runColumnsNoOrigin is a ledger before schema v11: origin came in v11.
	runColumnsNoOrigin = "id, task, role, harness, model, pane, status, started_at, ended_at, reason, actor, 'flow'"
	// runColumnsNoActorNoOrigin is a ledger at v1 or v2: neither column exists.
	runColumnsNoActorNoOrigin = "id, task, role, harness, model, pane, status, started_at, ended_at, reason, NULL, 'flow'"
)

// runSelect returns the run column list this ledger can read.
func (l *Ledger) runSelect() string {
	switch {
	case l.noActor && l.noOrigin:
		return runColumnsNoActorNoOrigin
	case l.noActor:
		return runColumnsNoActor
	case l.noOrigin:
		return runColumnsNoOrigin
	}
	return runColumns
}

// OpenReadOnly opens an existing ledger file read-only (SQLite mode=ro). It
// runs no migration and writes nothing, so a reader such as the board can run
// while another process migrates or writes the ledger without disturbing it.
// Every write method returns an error on the returned Ledger. A missing file is
// an error: the file is not created. A ledger at an older schema version is
// read with the columns it has.
func OpenReadOnly(path string) (*Ledger, error) {
	if err := guardPath(path); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("open ledger read-only: %w", err)
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, fmt.Errorf("open ledger read-only: %w", err)
	}
	// A file: URI carries mode=ro; the driver opens with SQLITE_OPEN_URI.
	dsn := ledgerURI(filepath.ToSlash(abs), "ro")
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open ledger read-only: %w", err)
	}
	l := &Ledger{db: db}
	if l.noDiffstat, err = l.missingColumn("tasks", "diffstat"); err != nil {
		db.Close()
		return nil, err
	}
	if l.noTaskDecision, err = l.missingColumn("tasks", "decision"); err != nil {
		db.Close()
		return nil, err
	}
	if l.noActor, err = l.missingColumn("runs", "actor"); err != nil {
		db.Close()
		return nil, err
	}
	if l.noOrigin, err = l.missingColumn("runs", "origin"); err != nil {
		db.Close()
		return nil, err
	}
	if l.noResume, err = l.missingColumn("tasks", "request"); err != nil {
		db.Close()
		return nil, err
	}
	if l.noPushes, err = l.missingTable("pushes"); err != nil {
		db.Close()
		return nil, err
	}
	if l.noPaneQueue, err = l.missingTable("pane_queue"); err != nil {
		db.Close()
		return nil, err
	}
	if l.noDecisions, err = l.missingTable("decisions"); err != nil {
		db.Close()
		return nil, err
	}
	if !l.noDecisions {
		if l.noOpenDecisions, err = l.missingColumn("decisions", "open"); err != nil {
			db.Close()
			return nil, err
		}
	}
	return l, nil
}

// ledgerURI builds the file: URI for mode (ro or rw) from an absolute path
// with forward slashes. A Windows path such as C:/Users/a gets a leading slash,
// so the drive letter sits in the path and not in the URI authority.
func ledgerURI(abs, mode string) string {
	if len(abs) >= 2 && abs[1] == ':' && isASCIILetter(abs[0]) {
		abs = "/" + abs
	}
	return (&url.URL{Scheme: "file", Path: abs, RawQuery: "mode=" + mode + "&_busy_timeout=5000"}).String()
}

// isASCIILetter reports whether b is an ASCII letter.
func isASCIILetter(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// missingTable reports whether the ledger has no table called table. A
// read-only ledger before schema v5 has no decisions table; its reads answer
// with no rows instead of failing.
func (l *Ledger) missingTable(table string) (bool, error) {
	var found int
	err := l.db.QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table,
	).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("read ledger schema: %w", err)
	}
	return found == 0, nil
}

// missingColumn reports whether table lacks column, so a read-only ledger at an
// older schema version selects a stand-in for it instead of failing.
func (l *Ledger) missingColumn(table, column string) (bool, error) {
	var found int
	err := l.db.QueryRow(
		"SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?", table, column,
	).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("read ledger schema: %w", err)
	}
	return found == 0, nil
}

// MaxEventID returns the highest event id in the ledger, or 0 when there are
// no events. It reads across all tasks.
func (l *Ledger) MaxEventID() (int64, error) {
	var max sql.NullInt64
	err := l.db.QueryRow("SELECT MAX(id) FROM events").Scan(&max)
	if err != nil {
		return 0, fmt.Errorf("max event id: %w", err)
	}
	if !max.Valid {
		return 0, nil
	}
	return max.Int64, nil
}

// EventsSince returns events with id > afterID in ascending id order across all
// tasks, at most limit rows. A limit <= 0 means 100. It is used to feed the
// architect pane with new events since the last cursor position.
func (l *Ledger) EventsSince(afterID int64, limit int) ([]Event, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := l.db.Query(
		"SELECT id, task, time, kind, line FROM events WHERE id > ? ORDER BY id ASC LIMIT ?",
		afterID, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("events since: %w", err)
	}
	defer rows.Close()

	var events []Event
	for rows.Next() {
		var event Event
		if err := rows.Scan(&event.ID, &event.Task, &event.Time, &event.Kind, &event.Line); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate events: %w", err)
	}
	return events, nil
}
