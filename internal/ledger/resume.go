package ledger

import (
	"database/sql"
	"errors"
	"fmt"
)

// The three columns added at schema v4 hold what a resume needs: the request
// that started the task (opaque JSON; the ledger does not know its shape), the
// worktree path, and the pid of the client process. A row written before v4
// has NULL in all three and reads as not set.

// SetTaskRequest stores the request that started a task as opaque JSON and the
// worktree path the task works in. It refuses an empty id, empty JSON, and a
// task that does not exist.
func (l *Ledger) SetTaskRequest(id, requestJSON, worktree string) error {
	if id == "" {
		return errors.New("set task request: id is empty")
	}
	if requestJSON == "" {
		return errors.New("set task request: request is empty")
	}
	return l.updateTask("set task request", id,
		"UPDATE tasks SET request = ?, worktree = ? WHERE id = ?", requestJSON, worktree)
}

// TaskRequest reads the stored request and worktree path of a task. ok is
// false when the task has no request (a row from before schema v4, or a task
// that never reached a worktree). It refuses an empty id and a task that does
// not exist.
func (l *Ledger) TaskRequest(id string) (requestJSON, worktree string, ok bool, err error) {
	if id == "" {
		return "", "", false, errors.New("task request: id is empty")
	}
	if l.noResume {
		// Older schemas have no request column; the task still has to exist,
		// so an unknown id is refused exactly as it is on a current schema.
		if err := l.taskExists("task request", id); err != nil {
			return "", "", false, err
		}
		return "", "", false, nil
	}
	var request, dir sql.NullString
	err = l.db.QueryRow("SELECT request, worktree FROM tasks WHERE id = ?", id).Scan(&request, &dir)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, fmt.Errorf("task request: task %q not found", id)
	}
	if err != nil {
		return "", "", false, fmt.Errorf("task request: %w", err)
	}
	return request.String, dir.String, request.Valid, nil
}

// SetClientPID records the pid of the client process that started a task, so a
// resume can tell a client that died from one that is still running. It
// refuses an empty id, a pid that is not positive, and a task that does not
// exist.
func (l *Ledger) SetClientPID(id string, pid int) error {
	if id == "" {
		return errors.New("set client pid: id is empty")
	}
	if pid <= 0 {
		return fmt.Errorf("set client pid: pid %d is not positive", pid)
	}
	return l.updateTask("set client pid", id,
		"UPDATE tasks SET client_pid = ? WHERE id = ?", pid)
}

// ClientPID reads the pids recorded for a task. ok is false when no pid was
// recorded. It refuses an empty id and a task that does not exist.
func (l *Ledger) ClientPID(id string) (pid int, ok bool, err error) {
	if id == "" {
		return 0, false, errors.New("client pid: id is empty")
	}
	if l.noResume {
		// Older schemas have no client_pid column; the task still has to
		// exist, so an unknown id is refused as on a current schema.
		if err := l.taskExists("client pid", id); err != nil {
			return 0, false, err
		}
		return 0, false, nil
	}
	var stored sql.NullInt64
	err = l.db.QueryRow("SELECT client_pid FROM tasks WHERE id = ?", id).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, fmt.Errorf("client pid: task %q not found", id)
	}
	if err != nil {
		return 0, false, fmt.Errorf("client pid: %w", err)
	}
	return int(stored.Int64), stored.Valid, nil
}

// taskExists reports whether the task exists, so a getter that reads a column
// an older read-only ledger lacks still refuses an unknown task.
func (l *Ledger) taskExists(op, id string) error {
	var found int
	if err := l.db.QueryRow("SELECT COUNT(*) FROM tasks WHERE id = ?", id).Scan(&found); err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	if found == 0 {
		return fmt.Errorf("%s: task %q not found", op, id)
	}
	return nil
}

// updateTask runs one statement that updates exactly the named task and
// reports a task that does not exist instead of passing silently.
func (l *Ledger) updateTask(op, id, query string, args ...any) error {
	res, err := l.db.Exec(query, append(args, id)...)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	if n == 0 {
		return fmt.Errorf("%s: task %q not found", op, id)
	}
	return nil
}

// ClaimClientPID takes ownership of a task for the client with pid to, but only
// while the stored client_pid is still from: one UPDATE compares and writes, so
// two clients that planned from the same stored pid cannot both win. from 0
// means the stored pid is NULL (unknown). It reports whether this client took
// the task; false with a nil error means another client got there first, and an
// unknown task is an error. It refuses an empty id and a pid that is not
// positive.
func (l *Ledger) ClaimClientPID(id string, from, to int) (bool, error) {
	if id == "" {
		return false, errors.New("claim client pid: id is empty")
	}
	if to <= 0 {
		return false, fmt.Errorf("claim client pid: pid %d is not positive", to)
	}
	if l.noResume {
		return false, errors.New("claim client pid: the ledger has no client_pid column")
	}
	query := "UPDATE tasks SET client_pid = ? WHERE id = ? AND client_pid = ?"
	args := []any{to, id, from}
	if from <= 0 {
		query = "UPDATE tasks SET client_pid = ? WHERE id = ? AND client_pid IS NULL"
		args = []any{to, id}
	}
	res, err := l.db.Exec(query, args...)
	if err != nil {
		return false, fmt.Errorf("claim client pid: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("claim client pid: %w", err)
	}
	if n == 0 {
		// Either another client changed the pid, or the task does not exist.
		if err := l.taskExists("claim client pid", id); err != nil {
			return false, err
		}
		return false, nil
	}
	return true, nil
}

// ClaimTask claims the task for pid to and sets it working in one statement,
// only while the stored pid is from and the stored status still matches.
func (l *Ledger) ClaimTask(id string, from, to int, status string) (bool, error) {
	if id == "" {
		return false, errors.New("claim task: id is empty")
	}
	if to <= 0 {
		return false, fmt.Errorf("claim task: pid %d is not positive", to)
	}
	if status == "" {
		return false, errors.New("claim task: status is empty")
	}
	if l.noResume {
		return false, errors.New("claim task: the ledger has no client_pid column")
	}
	query := "UPDATE tasks SET client_pid = ?, status = 'working', finished_at = NULL WHERE id = ? AND client_pid = ? AND status = ?"
	args := []any{to, id, from, status}
	if from <= 0 {
		query = "UPDATE tasks SET client_pid = ?, status = 'working', finished_at = NULL WHERE id = ? AND client_pid IS NULL AND status = ?"
		args = []any{to, id, status}
	}
	res, err := l.db.Exec(query, args...)
	if err != nil {
		return false, fmt.Errorf("claim task: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("claim task: %w", err)
	}
	if n == 0 {
		// The pid or the status moved, or the task does not exist.
		if err := l.taskExists("claim task", id); err != nil {
			return false, err
		}
		return false, nil
	}
	return true, nil
}
