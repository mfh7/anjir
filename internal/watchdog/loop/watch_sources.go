package loop

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/report"
	"github.com/mfh7/anjir/v2/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/watchdog/seat"
)

// ledgerRuns adapts *ledger.Ledger to RunSource. It also knows where the
// worktrees live, so every run carries the worktree the flow gave it: the
// folder-trust rule can only answer a path that is that worktree.
type ledgerRuns struct {
	l         *ledger.Ledger
	worktrees string
}

// RunningRuns returns the ledger's running runs as RunInfo. The worktree of a
// run is its task's directory under the project's worktrees_dir, the same path
// the flow checks out and prompts the agent with.
//
// A run whose started_at does not parse gets a zero Started instead of failing
// the whole call: the ledger now handles this internally, so one bad row does
// not cost the watchdog every other run. Zero means an unknown start, which the
// watchdog handles fail closed (row a then never relaunches that run).
func (s ledgerRuns) RunningRuns() ([]RunInfo, error) {
	runs, err := s.l.RunningRuns()
	if err != nil {
		return nil, err
	}
	out := make([]RunInfo, 0, len(runs))
	for _, r := range runs {
		out = append(out, RunInfo{
			RunID:    r.ID,
			Task:     r.Task,
			Role:     r.Role,
			Writer:   s.isWriterRun(r),
			Harness:  r.Harness,
			Pane:     r.Pane,
			Started:  r.Started,
			Worktree: s.taskWorktree(r.Task),
		})
	}
	return out, nil
}

// isWriterRun reports whether the run fills the writer seat that its task's
// stored request names. A run with no role is not one; the observer knows the
// seat of the writer role without a lookup. An unreadable request counts as not
// a writer.
func (s ledgerRuns) isWriterRun(r ledger.RunningRun) bool {
	if r.Role == "" {
		return false
	}
	encoded, _, ok, err := s.l.TaskRequest(r.Task)
	if err != nil || !ok {
		return false
	}
	var req struct{ Seat string }
	if json.Unmarshal([]byte(encoded), &req) != nil {
		return false
	}
	return req.Seat == r.Role
}

// taskWorktree returns the worktree path stored for a task, else the directory
// under the project's worktrees_dir, or "" when the
// project has no worktrees directory: an unknown worktree must not match any
// dialog path (the folder-trust rule fails closed).
func (s ledgerRuns) taskWorktree(task string) string {
	if s.worktrees == "" || task == "" {
		return ""
	}
	if _, dir, _, err := s.l.TaskRequest(task); err == nil && dir != "" {
		return dir
	}
	abs, err := filepath.Abs(filepath.Join(s.worktrees, task))
	if err != nil {
		return ""
	}
	return abs
}

// herdrPanes adapts herdr to PaneSource.
type herdrPanes struct {
	c *herdr.Client
}

// State reads the pane's state through the herdr client.
func (s herdrPanes) State(ctx context.Context, pane string) (PaneState, error) {
	return s.c.PaneState(ctx, pane)
}

// Tail reads the pane's last lines from herdr.
func (s herdrPanes) Tail(ctx context.Context, pane string, lines int) (string, error) {
	return s.c.Read(ctx, pane, lines)
}

// PaneSession reads the pane's agent session through the herdr client.
func (s herdrPanes) PaneSession(ctx context.Context, pane string) (herdr.PaneSession, error) {
	return s.c.PaneSession(ctx, pane)
}

// inboxReports adapts the report inbox directory to ReportSource.
type inboxReports struct{ dir string }

// Filed reports whether a report of the role was filed at or after since,
// unconsumed or consumed; see report.Filed.
func (s inboxReports) Filed(task, role string, since time.Time) bool {
	return report.Filed(s.dir, task, role, since)
}

// ledgerTasks adapts *ledger.Ledger to TaskSource.
type ledgerTasks struct{ l *ledger.Ledger }

// OpenTasks counts the tasks that are still open, working or in review.
func (s ledgerTasks) OpenTasks() (int, error) {
	tasks, err := s.l.Tasks()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, t := range tasks {
		switch t.Status {
		case "open", "working", "review":
			n++
		}
	}
	return n, nil
}

// NewestFinished returns the id of the newest task whose status is done, closed
// or stopped, or "" when there is none. Newest is the highest number in T-<n>,
// compared as a number, so T-100 is newer than T-99. A task id without a
// number is skipped.
func (s ledgerTasks) NewestFinished() (string, error) {
	tasks, err := s.l.Tasks()
	if err != nil {
		return "", err
	}
	best := ""
	var bestN int64 = -1
	for _, t := range tasks {
		switch t.Status {
		case "done", "closed", "stopped":
		default:
			continue
		}
		n, ok := taskNumber(t.ID)
		if !ok || n <= bestN {
			continue
		}
		best, bestN = t.ID, n
	}
	return best, nil
}

// NudgedAfter returns the manager.nudged-after setting, or "" when it is unset.
func (s ledgerTasks) NudgedAfter() (string, error) {
	id, _, err := s.l.Setting(managerNudgedAfterKey)
	return id, err
}

// taskNumber parses the number of a task id T-<n>. The bool is false for any
// other shape.
func taskNumber(id string) (int64, bool) {
	digits, ok := strings.CutPrefix(id, "T-")
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

// ledgerEvents adapts *ledger.Ledger to EventSource.
type ledgerEvents struct{ l *ledger.Ledger }

// WatchdogEvents returns the lines of the task's watchdog events, oldest first.
func (s ledgerEvents) WatchdogEvents(task string) ([]string, error) {
	events, err := s.l.Events(task)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, e := range events {
		if e.Kind == "watchdog" {
			lines = append(lines, e.Line)
		}
	}
	return lines, nil
}

// LastWatchdogAction returns the time of the newest watchdog action of the task
// whose line starts with prefix and names pane. The pane is compared as the
// count compares it, so "nudge p1" never matches "nudge p10".
func (s ledgerEvents) LastWatchdogAction(task, prefix, pane string) (time.Time, bool, error) {
	events, err := s.l.Events(task)
	if err != nil {
		return time.Time{}, false, err
	}
	var last time.Time
	for _, e := range events {
		if e.Kind != "watchdog" {
			continue
		}
		got, ok := eventPane(e.Line, prefix)
		if !ok || got != pane {
			continue
		}
		t, err := time.Parse(time.RFC3339, e.Time)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("event %d time %q: %w", e.ID, e.Time, err)
		}
		last = t
	}
	return last, !last.IsZero(), nil
}

// ManagerEventsSince returns the manager nudge lines written at or after
// since, oldest first. It reads the whole events table, not only the tasks
// with a running run and not only the tasks that exist, so a row recorded
// without a task id is included. The observer passes the start of the current
// idle episode, so the count is per episode, not for the life of the project.
func (s ledgerEvents) ManagerEventsSince(since time.Time) ([]string, error) {
	return s.l.EventLinesSince("watchdog", watchdog.EventManagerNudge, since)
}

// managerPane adapts the manager pane setting to ManagerSource.
type managerPane struct {
	l     *ledger.Ledger
	panes PaneSource
	// key is the ledger setting that remembers the manager pane id; the app
	// owns the name and passes it in.
	key string
}

// State reads the manager pane id from the ledger setting and its state.
func (s managerPane) State(ctx context.Context) (PaneState, bool, error) {
	pane, ok, err := s.l.Setting(s.key)
	if err != nil {
		return PaneState{}, false, err
	}
	if !ok || pane == "" {
		return PaneState{}, false, nil
	}
	st, err := s.panes.State(ctx, pane)
	if err != nil {
		return PaneState{}, true, err
	}
	return st, true, nil
}

// Pane returns the manager pane id from the ledger setting; the bool is false
// when no manager pane is configured.
func (s managerPane) Pane() (string, bool, error) {
	pane, ok, err := s.l.Setting(s.key)
	if err != nil {
		return "", false, err
	}
	if !ok || pane == "" {
		return "", false, nil
	}
	return pane, true, nil
}

// SystemClock is the real clock.
type SystemClock struct{}

// Now returns the current time.
func (SystemClock) Now() time.Time { return time.Now() }

// NewLedgerObserver wires an observer to the real sources: the ledger, the
// herdr runner, the report inbox directory and the ledger settings that name
// the manager and architect panes (managerKey, architectKey). claudeHome is the
// Claude config home used when the claude.home setting is unset. seats names
// the seats of the four roles, which the caller reads from the project.
func NewLedgerObserver(l *ledger.Ledger, r herdr.Runner, inbox, worktrees string, stallAfter time.Duration, managerKey, architectKey, claudeHome string, seats SeatNames) *Observer {
	panes := herdrPanes{c: herdr.New(r)}
	manager := managerPane{l: l, panes: panes, key: managerKey}
	o := NewObserver(
		ledgerRuns{l: l, worktrees: worktrees},
		panes,
		inboxReports{dir: inbox},
		ledgerTasks{l: l},
		ledgerEvents{l: l},
		manager,
		SystemClock{},
		stallAfter,
	)
	o.seats = seat.New(seat.Config{
		Panes:      panes,
		Settings:   l,
		ClaudeHome: claudeHome,
		Seats:      seat.DefaultSeats(seats.Manager, managerKey, seats.Architect, architectKey),
		Rows:       l,
		Manager:    manager,
	})
	o.WithAllIdle(l, architectKey, seats.Manager, seats.Architect)
	return o.WithRoles(seats.Writer, append([]string{seats.Reviewer}, seats.Reviewers...)...)
}

// SeatNames are the seats of the roles the observer needs. The names come from
// the caller: the loop holds none of its own.
type SeatNames struct {
	Writer, Reviewer, Manager, Architect string
	// Reviewers are the other seats that review (does = review).
	Reviewers []string
}
