package ledger

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// OriginFlow and OriginHand are the two origins of a run: a run the flow
// started, and a seat opened by hand.
const (
	OriginFlow = "flow"
	OriginHand = "hand"
)

// StartHandRun records a seat opened by hand as a running "hand" run. One write
// transaction checks: no running run of any origin, status stopped or done.
func (l *Ledger) StartHandRun(task, role, harness, model, pane, actor string) (int64, error) {
	if strings.TrimSpace(task) == "" {
		return 0, errors.New("start hand run: task is empty")
	}
	tx, err := l.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	var status string
	err = tx.QueryRow("SELECT status FROM tasks WHERE id = ?", task).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("start hand run: task %q not found", task)
	}
	if err != nil {
		return 0, fmt.Errorf("start hand run: query task: %w", err)
	}

	var running int64
	var runningRole string
	err = tx.QueryRow(
		"SELECT id, role FROM runs WHERE task = ? AND status = 'running' ORDER BY id LIMIT 1", task,
	).Scan(&running, &runningRole)
	switch {
	case err == nil:
		return 0, fmt.Errorf("start hand run: run %d (%s) is still running", running, runningRole)
	case !errors.Is(err, sql.ErrNoRows):
		return 0, fmt.Errorf("start hand run: query runs: %w", err)
	}
	if status != "stopped" && status != "done" {
		return 0, fmt.Errorf("start hand run: task %s has status %q; a seat is opened by hand only on a stopped or done task", task, status)
	}

	now := runTime(time.Now())
	res, err := tx.Exec(
		"INSERT INTO runs (task, role, harness, model, pane, status, started_at, actor, origin) VALUES (?, ?, ?, ?, ?, 'running', ?, ?, ?)",
		task, role, harness, model, pane, now, actor, OriginHand,
	)
	if err != nil {
		return 0, fmt.Errorf("insert hand run: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get hand run id: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit hand run: %w", err)
	}
	return id, nil
}

// EndHandRuns ends the running hand runs of a task with status and returns their
// panes; a role other than "" limits it to that seat.
func (l *Ledger) EndHandRuns(task, role, status string) ([]string, error) {
	if strings.TrimSpace(task) == "" {
		return nil, errors.New("end hand runs: task is empty")
	}
	if strings.TrimSpace(status) == "" {
		return nil, errors.New("end hand runs: status is empty")
	}
	query := "SELECT id, pane FROM runs WHERE task = ? AND origin = ? AND status = 'running' ORDER BY id"
	args := []any{task, OriginHand}
	if role != "" {
		query = "SELECT id, pane FROM runs WHERE task = ? AND origin = ? AND role = ? AND status = 'running' ORDER BY id"
		args = append(args, role)
	}
	rows, err := l.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("query hand runs: %w", err)
	}
	var ids []int64
	var panes []string
	for rows.Next() {
		var id int64
		var pane string
		if err := rows.Scan(&id, &pane); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan hand run: %w", err)
		}
		ids = append(ids, id)
		panes = append(panes, pane)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate hand runs: %w", err)
	}
	rows.Close()

	now := runTime(time.Now())
	for _, id := range ids {
		res, err := l.db.Exec(
			"UPDATE runs SET status = ?, ended_at = ?, reason = ? WHERE id = ? AND status = 'running'",
			status, now, status, id,
		)
		if err != nil {
			return nil, fmt.Errorf("end hand run %d: %w", id, err)
		}
		if _, err := res.RowsAffected(); err != nil {
			return nil, fmt.Errorf("end hand run %d: %w", id, err)
		}
	}
	return panes, nil
}
