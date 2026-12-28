package ledger

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Task represents a ticket or task in the ledger. Diffstat is the stored
// diffstat of the branch against its base, empty until flow records it.
type Task struct {
	ID         string
	Title      string
	Tier       string
	Status     string
	Branch     string
	CreatedAt  string
	FinishedAt sql.NullString
	Diffstat   string
	// Decision is the id of the decision that backed the run's overrides;
	// 0 means none.
	Decision int64
}

// Run represents an agent run in the ledger.
type Run struct {
	ID        int64
	Task      string
	Role      string
	Harness   string
	Model     string
	Pane      string
	Status    string
	StartedAt string
	EndedAt   sql.NullString
	Reason    sql.NullString
	Actor     sql.NullString
	// Origin is "flow" for a run of the flow and "hand" for a seat opened
	// by hand; a run from before the column reads as flow.
	Origin string
}

// Event represents an event in the ledger.
type Event struct {
	ID   int64
	Task string
	Time string
	Kind string
	Line string
}

// Ledger is the SQLite-backed ledger for tasks, runs, and events.
type Ledger struct {
	db *sql.DB
	// noDiffstat: a read-only ledger at schema v1 (see OpenReadOnly).
	noDiffstat bool
	// noPushes: a read-only ledger before schema v7 (see OpenReadOnly).
	noPushes bool
	// noPaneQueue: a read-only ledger before schema v10 (see OpenReadOnly).
	noPaneQueue bool
	// noTaskDecision: a read-only ledger before schema v8 (see OpenReadOnly).
	noTaskDecision bool
	// newTaskDecision is stored on every task NewTask creates; 0 means none.
	newTaskDecision int64
	// noActor: a read-only ledger before schema v3 (see OpenReadOnly).
	noActor bool
	// noResume: a read-only ledger before schema v4 (see OpenReadOnly).
	noResume bool
	// noDecisions: a read-only ledger before schema v5 (see OpenReadOnly).
	noDecisions bool
	// noOpenDecisions: a read-only ledger before schema v6 (see OpenReadOnly).
	noOpenDecisions bool
	// noOrigin: a read-only ledger before schema v11 (see OpenReadOnly).
	noOrigin bool
}

// Open opens or creates a ledger database at the given path.
// It creates the directory and file if needed, migrates the schema, and enables WAL mode.
func Open(path string) (*Ledger, error) {
	if err := guardPath(path); err != nil {
		return nil, err
	}
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("create directory: %w", err)
		}
	}

	// busy_timeout makes a second process wait for a write lock instead of
	// failing with "database is locked" when several processes open the ledger.
	db, err := sql.Open("sqlite", path+"?_busy_timeout=5000")
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// Switching to WAL needs an exclusive lock, and SQLite answers SQLITE_BUSY at
	// once, without calling the busy handler, when two processes meet on a new
	// database. Retrying for a short while is the documented way through.
	if err := retryBusy(func() error {
		_, err := db.Exec("PRAGMA journal_mode=WAL")
		return err
	}); err != nil {
		db.Close()
		return nil, fmt.Errorf("enable WAL: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Ledger{db: db}, nil
}

// retryBusy runs f again for up to about three seconds while it fails with a
// busy or locked error.
func retryBusy(f func() error) error {
	var err error
	for range 120 {
		if err = f(); err == nil || !isBusy(err) {
			return err
		}
		time.Sleep(25 * time.Millisecond)
	}
	return err
}

func isBusy(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "SQLITE_BUSY") || strings.Contains(msg, "database is locked")
}

// Close closes the ledger database.
func (l *Ledger) Close() error {
	return l.db.Close()
}

// SetNewTaskDecision makes every task this Ledger creates from now on record
// decision id (0 clears it). A run calls it once, after its decision was
// checked, so the task row carries the decision from its first moment.
func (l *Ledger) SetNewTaskDecision(id int64) {
	l.newTaskDecision = id
}

// NewTask creates a new task with the given title, tier, and branch.
// It returns the task ID in the format "T-<n>".
func (l *Ledger) NewTask(title, tier, branch string) (string, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	// One statement picks the next number and inserts the row, so two processes
	// creating tasks at the same moment cannot both pick the same id: SQLite runs
	// the statement under its write lock, and a second writer waits for it.
	var id string
	err := retryBusy(func() error {
		return l.db.QueryRow(
			`INSERT INTO tasks (id, title, tier, status, branch, created_at, decision)
			 SELECT 'T-' || (COALESCE(MAX(CAST(SUBSTR(id, 3) AS INTEGER)), 0) + 1), ?, ?, 'open', ?, ?, NULLIF(?, 0) FROM tasks
			 RETURNING id`,
			title, tier, branch, now, l.newTaskDecision,
		).Scan(&id)
	})
	if err != nil {
		return "", fmt.Errorf("insert task: %w", err)
	}
	return id, nil
}

// SetStatus sets the status of a task.
// Valid statuses are: open, working, review, done, stopped, ready, closed.
// Ready is not a finished status: it keeps finished_at unset, like the open
// states. When status is set to done, stopped or closed, finished_at is set to
// the current time.
func (l *Ledger) SetStatus(id, status string) error {
	validStatuses := map[string]bool{
		"open":    true,
		"working": true,
		"review":  true,
		"done":    true,
		"stopped": true,
		"ready":   true,
		"closed":  true,
	}

	if !validStatuses[status] {
		return fmt.Errorf("invalid status: %s", status)
	}

	var finishedAt sql.NullString
	if status == "done" || status == "stopped" || status == "closed" {
		finishedAt.String = time.Now().UTC().Format(time.RFC3339)
		finishedAt.Valid = true
	}

	if _, err := l.db.Exec(
		"UPDATE tasks SET status = ?, finished_at = ? WHERE id = ?",
		status, finishedAt, id,
	); err != nil {
		return fmt.Errorf("update task status: %w", err)
	}

	return nil
}

// SetBranch sets the branch a task works on. flow calls it as soon as the
// task ID and branch name are known, so a dispatched task is never recorded
// with an empty branch.
func (l *Ledger) SetBranch(id, branch string) error {
	if _, err := l.db.Exec(
		"UPDATE tasks SET branch = ? WHERE id = ?",
		branch, id,
	); err != nil {
		return fmt.Errorf("update task branch: %w", err)
	}
	return nil
}

// SetDiffstat stores the diffstat of a task's branch against its base. flow
// records it before landing, so the summary keeps it after the branch is gone.
func (l *Ledger) SetDiffstat(id, text string) error {
	if _, err := l.db.Exec(
		"UPDATE tasks SET diffstat = ? WHERE id = ?",
		text, id,
	); err != nil {
		return fmt.Errorf("update task diffstat: %w", err)
	}
	return nil
}

// ErrTaskNotFound reports a task id the ledger does not hold. Callers that
// answer a missing task differently from a read failure match it with
// errors.Is.
var ErrTaskNotFound = errors.New("task not found")

// Task retrieves a task by ID.
func (l *Ledger) Task(id string) (Task, error) {
	var task Task
	err := l.db.QueryRow(
		"SELECT "+l.taskSelect()+" FROM tasks WHERE id = ?",
		id,
	).Scan(&task.ID, &task.Title, &task.Tier, &task.Status, &task.Branch, &task.CreatedAt, &task.FinishedAt, &task.Diffstat, &task.Decision)

	if err == sql.ErrNoRows {
		return Task{}, fmt.Errorf("%w: %s", ErrTaskNotFound, id)
	}
	if err != nil {
		return Task{}, fmt.Errorf("get task: %w", err)
	}

	return task, nil
}

// Tasks retrieves all tasks.
func (l *Ledger) Tasks() ([]Task, error) {
	rows, err := l.db.Query(
		"SELECT " + l.taskSelect() + " FROM tasks ORDER BY id",
	)
	if err != nil {
		return nil, fmt.Errorf("query tasks: %w", err)
	}
	defer rows.Close()

	var tasks []Task
	for rows.Next() {
		var task Task
		if err := rows.Scan(&task.ID, &task.Title, &task.Tier, &task.Status, &task.Branch, &task.CreatedAt, &task.FinishedAt, &task.Diffstat, &task.Decision); err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		tasks = append(tasks, task)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tasks: %w", err)
	}

	return tasks, nil
}

// runTime formats a run boundary in UTC with nine fractional digits, so every
// new boundary has a fraction. Whole-second values written by earlier versions
// have none; app.Show tells them apart by that.
func runTime(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000000000Z07:00")
}

// StartRun starts a new run for a task and returns the run ID.
func (l *Ledger) StartRun(task, role, harness, model, pane, actor string) (int64, error) {
	now := runTime(time.Now())

	result, err := l.db.Exec(
		"INSERT INTO runs (task, role, harness, model, pane, status, started_at, actor) VALUES (?, ?, ?, ?, ?, 'running', ?, ?)",
		task, role, harness, model, pane, now, actor,
	)
	if err != nil {
		return 0, fmt.Errorf("insert run: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("get run id: %w", err)
	}

	return id, nil
}

// SetRunPane moves a run to the pane it now works in, after a relaunch.
func (l *Ledger) SetRunPane(id int64, pane string) error {
	if _, err := l.db.Exec(
		"UPDATE runs SET pane = ? WHERE id = ?",
		pane, id,
	); err != nil {
		return fmt.Errorf("update run pane: %w", err)
	}
	return nil
}

// RunClaudeHomeKey is the ledger setting that records the Claude home a run's
// pane launched with: the flow writes it when it opens such a run, EndRun
// clears it, so it lives exactly while the run row is open - the only state
// the watchdog's provider-error gate reads it in (WATCHHOME).
func RunClaudeHomeKey(runID int64) string {
	return "run-claude-home:" + strconv.FormatInt(runID, 10)
}

// RunSessionKey is the ledger setting that records the id of the harness session
// a writer run works in. Like RunClaudeHomeKey it lives while the run is open: a
// resume reads it to find the session file of the writer it takes over.
func RunSessionKey(runID int64) string {
	return "run-session:" + strconv.FormatInt(runID, 10)
}

// EndRun ends a run and clears its recorded Claude home and session: every closer goes
// through it - the flow's run book, a gone-client stop, the hand-seat closers
// (WATCHHOME). A failed delete leaves a key nothing reads.
func (l *Ledger) EndRun(id int64, status, reason string) error {
	now := runTime(time.Now())

	var reasonNull sql.NullString
	if reason != "" {
		reasonNull.String = reason
		reasonNull.Valid = true
	}

	if _, err := l.db.Exec(
		"UPDATE runs SET status = ?, ended_at = ?, reason = ? WHERE id = ?",
		status, now, reasonNull, id,
	); err != nil {
		return fmt.Errorf("update run: %w", err)
	}
	_ = l.DeleteSetting(RunClaudeHomeKey(id))
	_ = l.DeleteSetting(RunSessionKey(id))

	return nil
}

// Runs retrieves all runs for a task.
func (l *Ledger) Runs(task string) ([]Run, error) {
	rows, err := l.db.Query(
		"SELECT "+l.runSelect()+" FROM runs WHERE task = ? ORDER BY id",
		task,
	)
	if err != nil {
		return nil, fmt.Errorf("query runs: %w", err)
	}
	defer rows.Close()

	var runs []Run
	for rows.Next() {
		var run Run
		if err := rows.Scan(&run.ID, &run.Task, &run.Role, &run.Harness, &run.Model, &run.Pane, &run.Status, &run.StartedAt, &run.EndedAt, &run.Reason, &run.Actor, &run.Origin); err != nil {
			return nil, fmt.Errorf("scan run: %w", err)
		}
		runs = append(runs, run)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate runs: %w", err)
	}

	return runs, nil
}

// Events retrieves all events for a task.
func (l *Ledger) Events(task string) ([]Event, error) {
	rows, err := l.db.Query(
		"SELECT id, task, time, kind, line FROM events WHERE task = ? ORDER BY id",
		task,
	)
	if err != nil {
		return nil, fmt.Errorf("query events: %w", err)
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

// LastEvent retrieves the last event of a given kind for a task.
// Returns the event line, a boolean indicating if it was found, and any error.
func (l *Ledger) LastEvent(task, kind string) (string, bool, error) {
	var line string
	err := l.db.QueryRow(
		"SELECT line FROM events WHERE task = ? AND kind = ? ORDER BY id DESC LIMIT 1",
		task, kind,
	).Scan(&line)

	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("get last event: %w", err)
	}

	return line, true, nil
}

// EventLines returns the lines of every event of the given kind that start
// with prefix, oldest first. It reads the whole events table, not only the
// tasks that exist: a row recorded without a task id (a manager nudge is not
// tied to a task) is included, so the manager nudge cap survives a restart.
func (l *Ledger) EventLines(kind, prefix string) ([]string, error) {
	rows, err := l.db.Query(
		"SELECT line FROM events WHERE kind = ? AND substr(line, 1, ?) = ? ORDER BY id",
		kind, len([]rune(prefix)), prefix,
	)
	if err != nil {
		return nil, fmt.Errorf("query event lines: %w", err)
	}
	defer rows.Close()

	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, fmt.Errorf("scan event line: %w", err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate event lines: %w", err)
	}
	return lines, nil
}

// EventLinesSince returns the lines of every event of the given kind that
// start with prefix and whose time is at or after since, oldest first. It
// reads the whole events table, like EventLines, and compares the stored
// RFC3339 time as a time, not as text.
func (l *Ledger) EventLinesSince(kind, prefix string, since time.Time) ([]string, error) {
	rows, err := l.db.Query(
		"SELECT line, time FROM events WHERE kind = ? AND substr(line, 1, ?) = ? ORDER BY id",
		kind, len([]rune(prefix)), prefix,
	)
	if err != nil {
		return nil, fmt.Errorf("query event lines: %w", err)
	}
	defer rows.Close()

	var lines []string
	for rows.Next() {
		var line, at string
		if err := rows.Scan(&line, &at); err != nil {
			return nil, fmt.Errorf("scan event line: %w", err)
		}
		t, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return nil, fmt.Errorf("event time %q: %w", at, err)
		}
		if t.Before(since) {
			continue
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate event lines: %w", err)
	}
	return lines, nil
}

// Setting retrieves a setting by key.
// Returns the value, a boolean indicating if it was found, and any error.
func (l *Ledger) Setting(key string) (string, bool, error) {
	var value string
	err := l.db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&value)

	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("get setting: %w", err)
	}

	return value, true, nil
}

// SetSetting sets a setting.
func (l *Ledger) SetSetting(key, value string) error {
	// Use INSERT OR REPLACE for upsert
	if _, err := l.db.Exec(
		"INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)",
		key, value,
	); err != nil {
		return fmt.Errorf("set setting: %w", err)
	}

	return nil
}

// DeleteSetting removes a setting. It refuses an empty key: a caller that lost
// its identity fails closed instead of deleting the row of the empty key.
func (l *Ledger) DeleteSetting(key string) error {
	if key == "" {
		return fmt.Errorf("delete setting: key is empty")
	}
	if _, err := l.db.Exec("DELETE FROM settings WHERE key = ?", key); err != nil {
		return fmt.Errorf("delete setting: %w", err)
	}
	return nil
}

// CloseTask closes a task with a reason. The task must be open, stopped or
// ready. The reason is truncated to 200 runes.
// Returns an error for an empty reason, an unknown task, or any other status.
func (l *Ledger) CloseTask(id, reason string) error {
	if reason == "" {
		return fmt.Errorf("close: reason is empty")
	}

	// Truncate reason to 200 runes
	runes := []rune(reason)
	if len(runes) > 200 {
		reason = string(runes[:200])
	}

	tx, err := l.db.Begin()
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Check eligibility and get current status within the transaction
	var status string
	err = tx.QueryRow("SELECT status FROM tasks WHERE id = ?", id).Scan(&status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("close: task %q not found", id)
		}
		return fmt.Errorf("query task: %w", err)
	}

	if status != "open" && status != "stopped" && status != "ready" {
		return fmt.Errorf("close: cannot close task with status %q", status)
	}

	// Set status to closed and finished_at
	finishedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(
		"UPDATE tasks SET status = 'closed', finished_at = ? WHERE id = ? AND status IN ('open', 'stopped', 'ready')",
		finishedAt, id,
	); err != nil {
		return fmt.Errorf("update task status: %w", err)
	}

	// Record the close event
	if _, err := tx.Exec(
		"INSERT INTO events (task, time, kind, line) VALUES (?, ?, 'close', ?)",
		id, finishedAt, reason,
	); err != nil {
		return fmt.Errorf("insert close event: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}
