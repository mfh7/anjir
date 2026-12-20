package loop

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/seat"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/report"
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

// taskLedger is the part of *ledger.Ledger that ledgerTasks reads.
type taskLedger interface {
	Tasks() ([]ledger.Task, error)
	LastEvent(task, kind string) (string, bool, error)
	Setting(key string) (string, bool, error)
}

// heldReadyPrefix starts the merge line flow records for a held ready task
// (internal/flow/ready.go); the loop does not import flow.
const heldReadyPrefix = "ready: held "

// ledgerTasks adapts *ledger.Ledger to TaskSource.
type ledgerTasks struct{ l taskLedger }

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

// ActiveTasks counts open, working, review and ready: the manager's state-1
// vocabulary of an active ticket (STOPWAKE, GitHub #61 stage 2).
func (s ledgerTasks) ActiveTasks() (int, error) {
	tasks, err := s.l.Tasks()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, t := range tasks {
		switch t.Status {
		case "open", "working", "review", "ready":
			n++
		}
	}
	return n, nil
}

// Finished returns the newest finished task (done, closed or stopped), the
// tasks that are stopped now, newest first, at most maxStoppedListed, the
// tasks that wait ready to apply and the tasks held waiting for continue, each
// lowest task number first and each at most maxStoppedListed. A ready task is
// held when its newest merge event starts "ready: held "; a ready task with no
// merge event stays ready. Newest is the latest finished_at; a parsable time
// ranks above a missing or unparseable one, and ties fall to the higher
// T-<n>, compared as a number. A task id without a number is skipped.
func (s ledgerTasks) Finished() (FinishedTasks, error) {
	tasks, err := s.l.Tasks()
	if err != nil {
		return FinishedTasks{}, err
	}
	var finished, stopped, ready []ledger.Task
	for _, t := range tasks {
		if _, ok := taskNumber(t.ID); !ok {
			continue
		}
		switch t.Status {
		case "done", "closed":
			finished = append(finished, t)
		case "stopped":
			finished = append(finished, t)
			stopped = append(stopped, t)
		case "ready":
			ready = append(ready, t)
		}
	}
	var out FinishedTasks
	// The ready and held lists are set before the early return below: a ledger
	// whose only unfinished work waits ready still reports it. The lookup runs
	// once per ready task, before the display caps.
	sort.SliceStable(ready, func(i, j int) bool {
		a, _ := taskNumber(ready[i].ID)
		b, _ := taskNumber(ready[j].ID)
		return a < b
	})
	for _, t := range ready {
		line, ok, err := s.l.LastEvent(t.ID, "merge")
		if err != nil {
			return FinishedTasks{}, err
		}
		if ok && strings.HasPrefix(line, heldReadyPrefix) {
			out.Held = append(out.Held, t.ID)
		} else {
			out.Ready = append(out.Ready, t.ID)
		}
	}
	if len(out.Ready) > maxStoppedListed {
		out.Ready = out.Ready[:maxStoppedListed]
	}
	if len(out.Held) > maxStoppedListed {
		out.Held = out.Held[:maxStoppedListed]
	}
	if len(finished) == 0 {
		return out, nil
	}
	newest := finished[0]
	for _, t := range finished[1:] {
		if finishedAfter(t, newest) {
			newest = t
		}
	}
	if out.Newest, err = s.finishedTask(newest); err != nil {
		return FinishedTasks{}, err
	}
	sort.SliceStable(stopped, func(i, j int) bool { return finishedAfter(stopped[i], stopped[j]) })
	if len(stopped) > maxStoppedListed {
		stopped = stopped[:maxStoppedListed]
	}
	for _, t := range stopped {
		ft, err := s.finishedTask(t)
		if err != nil {
			return FinishedTasks{}, err
		}
		out.Stopped = append(out.Stopped, ft)
	}
	return out, nil
}

// finishedTask adds the reason: the newest escalate line of a stopped task, the
// newest close line of a closed one, nothing for a done one.
func (s ledgerTasks) finishedTask(t ledger.Task) (FinishedTask, error) {
	ft := FinishedTask{ID: t.ID, Status: t.Status}
	kind := ""
	switch t.Status {
	case "stopped":
		kind = "escalate"
	case "closed":
		kind = "close"
	default:
		return ft, nil
	}
	line, _, err := s.l.LastEvent(t.ID, kind)
	if err != nil {
		return FinishedTask{}, err
	}
	ft.Reason = stopReason(line)
	return ft, nil
}

// finishedAfter reports whether a finished later than b: a parsable finished_at
// ranks above none, then the later time, then the higher task number.
func finishedAfter(a, b ledger.Task) bool {
	ta, okA := finishTime(a)
	tb, okB := finishTime(b)
	if okA != okB {
		return okA
	}
	if okA && !ta.Equal(tb) {
		return ta.After(tb)
	}
	na, _ := taskNumber(a.ID)
	nb, _ := taskNumber(b.ID)
	return na > nb
}

// finishTime is the parsed finished_at of t; false when missing or unparseable.
func finishTime(t ledger.Task) (time.Time, bool) {
	if !t.FinishedAt.Valid {
		return time.Time{}, false
	}
	ts, err := time.Parse(time.RFC3339, t.FinishedAt.String)
	return ts, err == nil
}

// stopReason cuts an escalate or close line for a nudge: the text from
// "; worktree kept" on is dropped and at most maxReasonRunes runes remain.
func stopReason(line string) string {
	if i := strings.Index(line, "; worktree kept"); i >= 0 {
		line = line[:i]
	}
	line = strings.TrimSpace(line)
	if r := []rune(line); len(r) > maxReasonRunes {
		line = string(r[:maxReasonRunes])
	}
	return line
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

// WakeRowsSince lists the taskless watchdog rows written at or after since:
// the plain read behind the STOPWAKE recount. Which rows are wake rows is
// decided in watch_stopwake.go (wakeRows), so the wake semantics stay in the
// wake file and this adapter is the thin EventsSince read the dedupe uses.
func (s ledgerEvents) WakeRowsSince(since time.Time) ([]ledger.Event, error) {
	events, err := s.l.Events("")
	if err != nil {
		return nil, err
	}
	var out []ledger.Event
	for _, ev := range events {
		if ev.Kind != "watchdog" {
			continue
		}
		t, err := time.Parse(time.RFC3339, ev.Time)
		if err != nil {
			return nil, fmt.Errorf("event %d time %q: %w", ev.ID, ev.Time, err)
		}
		if !t.Before(since) {
			out = append(out, ev)
		}
	}
	return out, nil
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
