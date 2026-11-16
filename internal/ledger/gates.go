package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// States of a gate row: running while the process lives, then pass or fail.
// "lost" is derived from a running row whose pid is gone, never stored.
const (
	GateRunning = "running"
	GatePass    = "pass"
	GateFail    = "fail"
)

// ErrGateRunning is returned by StartGate when a gate of the same sha is
// already running.
var ErrGateRunning = errors.New("a gate of this sha is already running")

// Gate is one gate run: the command runs against SHA, start reads the row as
// running, and EndGate ends it. Detail is one short line, empty for a pass.
type Gate struct {
	ID        int64
	SHA       string
	Status    string
	Pid       int
	StartedAt time.Time
	EndedAt   time.Time
	Detail    string
}

// StartGate records a running gate of sha with pid, refusing a second running
// row of the same sha inside one write transaction.
func (l *Ledger) StartGate(sha string, pid int) (int64, error) {
	if sha == "" || pid < 1 {
		return 0, errors.New("a gate needs a sha and a running pid")
	}
	ctx := context.Background()
	conn, err := l.db.Conn(ctx)
	if err != nil {
		return 0, fmt.Errorf("start gate: %w", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return 0, fmt.Errorf("start gate: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	var running int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM gates WHERE sha = ? AND status = 'running'`, sha).Scan(&running); err != nil {
		return 0, fmt.Errorf("start gate: %w", err)
	}
	if running > 0 {
		return 0, ErrGateRunning
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var id int64
	if err := conn.QueryRowContext(ctx,
		`INSERT INTO gates (sha, status, pid, started_at) VALUES (?, 'running', ?, ?) RETURNING id`,
		sha, pid, now,
	).Scan(&id); err != nil {
		return 0, fmt.Errorf("start gate: %w", err)
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return 0, fmt.Errorf("start gate: %w", err)
	}
	committed = true
	return id, nil
}

// EndGate ends a running row with pass or fail and one detail line; a row that
// is no longer running is left unchanged.
func (l *Ledger) EndGate(id int64, status, detail string) error {
	if status != GatePass && status != GateFail {
		return fmt.Errorf("gate status %q is not pass or fail", status)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := l.db.Exec(
		`UPDATE gates SET status = ?, ended_at = ?, detail = ? WHERE id = ? AND status = 'running'`,
		status, now, detail, id,
	); err != nil {
		return fmt.Errorf("end gate: %w", err)
	}
	return nil
}

// TakeGate hands a claimed running row to its gate process by setting pid.
func (l *Ledger) TakeGate(id int64, pid int) error {
	if id < 1 || pid < 1 {
		return errors.New("take gate: id and pid must be positive")
	}
	res, err := l.db.Exec(`UPDATE gates SET pid = ? WHERE id = ? AND status = 'running'`, pid, id)
	if err != nil {
		return fmt.Errorf("take gate: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return fmt.Errorf("take gate: row %d is not running", id)
	}
	return nil
}

// Gates returns every recorded gate run, oldest first. A read-only ledger
// from before the gates table answers with no rows.
func (l *Ledger) Gates() ([]Gate, error) {
	var found int
	if err := l.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'gates'`).Scan(&found); err != nil {
		return nil, fmt.Errorf("read gates schema: %w", err)
	}
	if found == 0 {
		return []Gate{}, nil
	}
	rows, err := l.db.Query(`SELECT id, sha, status, pid, started_at, ended_at, COALESCE(detail, '') FROM gates ORDER BY id ASC`)
	if err != nil {
		return nil, fmt.Errorf("query gates: %w", err)
	}
	defer rows.Close()
	gates := []Gate{}
	for rows.Next() {
		var g Gate
		var started string
		var ended sql.NullString
		if err := rows.Scan(&g.ID, &g.SHA, &g.Status, &g.Pid, &started, &ended, &g.Detail); err != nil {
			return nil, fmt.Errorf("scan gate: %w", err)
		}
		if g.StartedAt, err = time.Parse(time.RFC3339Nano, started); err != nil {
			return nil, fmt.Errorf("gate %d start %q: %w", g.ID, started, err)
		}
		if ended.Valid {
			if g.EndedAt, err = time.Parse(time.RFC3339Nano, ended.String); err != nil {
				return nil, fmt.Errorf("gate %d end %q: %w", g.ID, ended.String, err)
			}
		}
		gates = append(gates, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate gates: %w", err)
	}
	return gates, nil
}

// LatestGate returns the newest gate row of sha. The second result is false
// when the sha has no row.
func (l *Ledger) LatestGate(sha string) (Gate, bool, error) {
	var g Gate
	var started string
	var ended sql.NullString
	err := l.db.QueryRow(
		`SELECT id, sha, status, pid, started_at, ended_at, COALESCE(detail, '') FROM gates WHERE sha = ? ORDER BY id DESC LIMIT 1`,
		sha,
	).Scan(&g.ID, &g.SHA, &g.Status, &g.Pid, &started, &ended, &g.Detail)
	if errors.Is(err, sql.ErrNoRows) {
		return Gate{}, false, nil
	}
	if err != nil {
		return Gate{}, false, fmt.Errorf("query gate: %w", err)
	}
	if g.StartedAt, err = time.Parse(time.RFC3339Nano, started); err != nil {
		return Gate{}, false, fmt.Errorf("gate %d start %q: %w", g.ID, started, err)
	}
	if ended.Valid {
		if g.EndedAt, err = time.Parse(time.RFC3339Nano, ended.String); err != nil {
			return Gate{}, false, fmt.Errorf("gate %d end %q: %w", g.ID, ended.String, err)
		}
	}
	return g, true, nil
}
