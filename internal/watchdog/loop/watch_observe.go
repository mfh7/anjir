package loop

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"time"

	"github.com/mfh7/anjir/v2/internal/decide"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/watchdog/seat"
)

const (
	// managerNudgedAfterKey is the ledger setting that remembers the finished
	// task the manager was last nudged after (D-10): the executor stores it when
	// that nudge is carried out, and the observer reads it back.
	managerNudgedAfterKey = "manager.nudged-after"
	// tailLines is how many lines of a pane the observer reads per tick.
	tailLines = 40
	// dialogTextRunes bounds the dialog text taken from the tail.
	dialogTextRunes = 400
	// reviewerRole is the report role of a reviewer run.
	reviewerRole = "reviewer"
)

// RunInfo is one run the ledger says is running.
type RunInfo struct {
	RunID int64
	Task  string
	Role  string
	// Writer is set when the run is in the writer seat its task's request
	// names (a write seat other than the code-writer).
	Writer  bool
	Harness string
	Pane    string
	// Started is the run's start, read by the ledger from its RFC3339
	// started_at. The zero time means unknown, and the watchdog then gets a
	// zero Run.StartedAt (fail closed: no row-a relaunch).
	Started  time.Time
	Worktree string // the run's worktree, when a source knows it
}

// PaneState is what a pane source reports about one pane. The type and the
// herdr read live in internal/herdr; the app only passes it around.
type PaneState = herdr.PaneState

// RunSource lists the runs the ledger still records as running.
type RunSource interface {
	RunningRuns() ([]RunInfo, error)
}

// PaneSource reads one pane's state and its last lines.
type PaneSource interface {
	State(ctx context.Context, pane string) (PaneState, error)
	Tail(ctx context.Context, pane string, lines int) (string, error)
}

// ReportSource reports whether a report of a task and role was filed at or
// after since, whether the flow has consumed it already or not. The empty role
// is the worker; "reviewer" is a reviewer.
type ReportSource interface {
	Filed(task, role string, since time.Time) bool
}

// TaskSource counts the tasks that are still open, names the newest task that
// finished (done, closed or stopped; "" when none), and returns the finished
// task the manager was last nudged after ("" when unset).
type TaskSource interface {
	OpenTasks() (int, error)
	NewestFinished() (string, error)
	NudgedAfter() (string, error)
}

// EventSource returns the lines of a task's watchdog events, oldest first,
// and the manager's watchdog history. The manager history is read from the
// start of the current idle episode (the observer's managerIdleSince, which
// lives only in memory), so an old episode's nudges do not count. A restarted
// observer starts a NEW episode with a count of zero, which allows one extra
// nudge per restart.
//
// LastWatchdogAction dates the newest recorded action that starts with prefix
// and names pane, so the observer can tell when a pane was nudged and row c can
// wait a full StallAfter from the nudge before it escalates.
type EventSource interface {
	WatchdogEvents(task string) ([]string, error)
	ManagerEventsSince(since time.Time) ([]string, error)
	LastWatchdogAction(task, prefix, pane string) (time.Time, bool, error)
}

// ManagerSource reads the manager pane's state. The bool reports whether a
// manager pane is configured at all. Pane returns the manager pane id, read
// only when the observer needs the manager screen (D-14).
type ManagerSource interface {
	State(ctx context.Context) (PaneState, bool, error)
	Pane() (string, bool, error)
}

// Clock is the observer's clock; tests use a fake.
type Clock interface {
	Now() time.Time
}

// TickResult is what one Tick observed. The watchdog input is embedded, so it
// can be passed to watchdog.Evaluate unchanged; Warnings names the sources
// that failed for one run without stopping the tick.
type TickResult struct {
	watchdog.Input
	Warnings []string
	// ManagerDialog is the dialog open in the MANAGER pane, nil when that pane
	// is not blocked (or cannot be read). The architect pane is never part of it.
	ManagerDialog *ManagerDialog
}

// ManagerDialog is what the observer saw in a blocked manager pane (D-98).
// Question is the dialog read from the screen tail; ReadErr is set instead when
// the tail could not be read, and the executor then fails closed.
type ManagerDialog struct {
	Pane     string
	Question *decide.Question
	ReadErr  string
	// TooLong is set when dialogFromTail cut the dialog text: the dialog is
	// longer than the kept text, so it is not readable whole (D-100).
	TooLong bool
}

// runSeen is the observer's memory of one run between ticks: the hash of the
// last tail it read, the status it saw, and when the pane last changed.
type runSeen struct {
	tail       uint64
	tailKnown  bool
	status     string
	lastOutput time.Time
}

// Observer turns the real world (ledger, herdr, report inbox) into a
// watchdog.Input. It starts no loop; the only effects it has are the seat
// background-job records and the job notices and escalate of D-16 (package seat).
// The first sighting of
// a pane starts that pane's silence clock at the observer's now, so a run seen
// for the first time needs a full StallAfter of observed silence before it can
// be judged stalled, however long ago it started. A zero now is never accepted
// as a sighting time: the run is skipped with a warning.
type Observer struct {
	runs       RunSource
	panes      PaneSource
	reports    ReportSource
	tasks      TaskSource
	events     EventSource
	manager    ManagerSource
	clock      Clock
	stallAfter time.Duration

	seen             map[int64]*runSeen
	managerIdleSince time.Time
	// lastRunLive is the last tick at which a run was live (D-18). It starts at
	// the observer's start time, so a restarted watchdog starts that clock at
	// start, and lives only in memory.
	lastRunLive time.Time

	// writerSeat is the seat of the writer role and reviewerSeats the names of
	// every seat that reviews, set by WithRoles. A run in the writer seat is a
	// writer; a run in any reviewer seat is a reviewer.
	writerSeat    string
	reviewerSeats map[string]bool

	// seats is the seat observer of the manager and the architect: the observed
	// models (O2) and the background jobs (D-16), see package seat. Nil turns it off.
	seats *seat.Seats
}

// NewObserver builds an observer over the given sources. stallAfter is passed
// to the watchdog input unchanged; zero means the watchdog default.
func NewObserver(runs RunSource, panes PaneSource, reports ReportSource, tasks TaskSource, events EventSource, manager ManagerSource, clock Clock, stallAfter time.Duration) *Observer {
	o := &Observer{
		runs:       runs,
		panes:      panes,
		reports:    reports,
		tasks:      tasks,
		events:     events,
		manager:    manager,
		clock:      clock,
		stallAfter: stallAfter,
		seen:       map[int64]*runSeen{},
	}
	if clock != nil {
		o.lastRunLive = clock.Now()
	}
	return o
}

// Tick reads every source once and returns the watchdog input. A failing
// RunSource fails the tick; a source error for one run only marks that run
// unknown and adds a warning.
func (o *Observer) Tick(ctx context.Context) (TickResult, error) {
	now := o.clock.Now()
	infos, err := o.runs.RunningRuns()
	if err != nil {
		return TickResult{}, fmt.Errorf("observe runs: %w", err)
	}

	var warnings []string
	counts, failed := o.readEvents(infos, &warnings)

	runs := make([]watchdog.Run, 0, len(infos))
	for _, info := range infos {
		run, warn, ok := o.observeRun(ctx, info, infos, now)
		warnings = append(warnings, warn...)
		if !ok {
			continue
		}
		if byPane, ok := counts[info.Task]; ok {
			run.Counts = byPane[info.Pane]
		}
		// The nudge time is what row c's escalate waits for. A failed or empty
		// lookup leaves LastNudge zero, and row c then measures the silence
		// from LastOutput, so a persistent lookup failure cannot silence the
		// run; the warning below keeps the failure visible.
		if run.Counts.Nudges > 0 {
			at, found, err := o.events.LastWatchdogAction(info.Task, watchdog.EventNudge, info.Pane)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("task %s: nudge time: %v", info.Task, err))
			} else if found {
				run.LastNudge = at
			}
		}
		if failed[info.Task] {
			// Without the task's history the caps are unknown, so the run must
			// not be acted on as if it had none.
			run.Status = "unknown"
			run.Dialog = nil
			run.HistoryUnavailable = true
		}
		runs = append(runs, run)
	}
	if len(runs) > 0 {
		o.lastRunLive = now
	}

	managerIdle := o.observeManager(ctx, now, &warnings)
	managerNudges := 0
	if managerIdle {
		n, ok := o.readManagerNudges(o.managerIdleSince, &warnings)
		if !ok {
			// Without the manager's history the nudge count is unknown; fail
			// closed instead of nudging again.
			managerIdle = false
		} else {
			managerNudges = n
		}
	}
	o.seats.ObserveModels(ctx, &warnings)
	// The API error of a seat that waits for input (D-83): the label, one event and
	// the notice per episode, in every watchdog mode. Nothing is typed into a seat.
	o.seats.ObserveAPIErrors(ctx, now, &warnings)
	// The seat jobs are read every tick: the process list is one ps call shared
	// by both seats, and it is made only when a seat waits for input (D-16).
	managerJobs := o.seats.ObserveJobs(ctx, now, &warnings)
	// The messages the sender queued for a blocked seat pane: one per seat per
	// tick, in every watchdog mode, like the job notices.
	o.seats.ObserveQueue(ctx, now, &warnings)
	// The notice of a seat whose pane is blocked on a dialog (D-75 Q2): once per
	// episode, in every watchdog mode, and nothing when notify_cmd is empty.
	o.seats.ObserveBlocked(ctx, now, &warnings)
	managerDialog := o.observeManagerDialog(ctx, &warnings)
	openTasks, openOK := o.observeOpenTasks(&warnings)
	newestFinished, nudgedAfter := o.observeFinished(openOK, &warnings)

	return TickResult{
		Input: watchdog.Input{
			Now:              now,
			StallAfter:       o.stallAfter,
			Runs:             runs,
			ManagerIdle:      managerIdle,
			OpenTasks:        openTasks,
			ManagerNudges:    managerNudges,
			ManagerIdleSince: o.managerIdleSince,
			LastRunLive:      o.lastRunLive,
			NewestFinished:   newestFinished,
			NudgedAfter:      nudgedAfter,
			// ManagerBackground: the manager has at least one background job in this
			// tick (D-14, D-16). A failed read counts as none.
			ManagerBackground: managerJobs > 0,
		},
		Warnings:      warnings,
		ManagerDialog: managerDialog,
	}, nil
}

// readEvents reads each task's watchdog events once per tick and returns the
// action counts per task and pane and the tasks whose history is unavailable.
func (o *Observer) readEvents(infos []RunInfo, warnings *[]string) (map[string]map[string]watchdog.Counts, map[string]bool) {
	counts := map[string]map[string]watchdog.Counts{}
	failed := map[string]bool{}
	read := map[string]bool{}
	for _, info := range infos {
		if read[info.Task] {
			continue
		}
		read[info.Task] = true
		lines, err := o.events.WatchdogEvents(info.Task)
		if err != nil {
			*warnings = append(*warnings, fmt.Sprintf("task %s: watchdog events: %v", info.Task, err))
			failed[info.Task] = true
			continue
		}
		counts[info.Task] = countEvents(lines)
	}
	return counts, failed
}

// readManagerNudges counts the manager nudges written since the start of the
// current idle episode. A zero since means the manager is not idle, so the
// count is zero and no read is needed.
func (o *Observer) readManagerNudges(since time.Time, warnings *[]string) (int, bool) {
	if since.IsZero() {
		return 0, true
	}
	lines, err := o.events.ManagerEventsSince(since)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager events: %v", err))
		return 0, false
	}
	return countManagerNudges(lines), true
}

// observeRun builds one watchdog run from the pane and report sources. The
// bool is false when the run must be skipped: a zero clock cannot date a
// sighting, so the run is left out instead of being judged against it.
func (o *Observer) observeRun(ctx context.Context, info RunInfo, all []RunInfo, now time.Time) (watchdog.Run, []string, bool) {
	var warnings []string
	if now.IsZero() {
		warnings = append(warnings, fmt.Sprintf("run %d pane %s: clock is zero, skipping", info.RunID, info.Pane))
		return watchdog.Run{}, warnings, false
	}
	run := watchdog.Run{
		RunID:          info.RunID,
		Task:           info.Task,
		Pane:           info.Pane,
		Role:           info.Role,
		Writer:         info.Writer || (o.writerSeat != "" && info.Role == o.writerSeat),
		Launched:       true,
		StartedAt:      info.Started,
		ReportFiled:    o.reports.Filed(info.Task, o.reportRole(info.Role), info.Started),
		ReviewerActive: o.reviewerActive(info, all),
	}

	seen := o.seen[info.RunID]
	if seen == nil {
		// The first sighting of a pane starts its silence clock at now, never
		// at the run's start time: a run seen for the first time long after it
		// started gets a full StallAfter of observed silence before it can
		// stall. The first tail is not a change, so it does not move the mark.
		seen = &runSeen{lastOutput: now}
		o.seen[info.RunID] = seen
	}

	ps, err := o.panes.State(ctx, info.Pane)
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("run %d pane %s: %v", info.RunID, info.Pane, err))
		ps = PaneState{Status: "unknown"}
		run.SourceError = true
	}

	// A pane the source reported cleanly as absent has no tail to read. Asking
	// for one would report pane_not_found as a source error and suppress the
	// row-a relaunch the missing pane must get.
	var tail string
	var tailErr error
	if err != nil || ps.Exists {
		tail, tailErr = o.panes.Tail(ctx, info.Pane, tailLines)
		if tailErr != nil {
			warnings = append(warnings, fmt.Sprintf("run %d pane %s: %v", info.RunID, info.Pane, tailErr))
			run.SourceError = true
		}
	}

	status := ps.Status
	if !ps.Exists || tailErr != nil || status == "" {
		status = "unknown"
	}

	// A changed status counts as output, like a changed tail.
	if seen.tailKnown && status != seen.status {
		seen.lastOutput = now
	}
	if tailErr == nil {
		h := hashTail(tail)
		if seen.tailKnown && h != seen.tail {
			seen.lastOutput = now
		}
		seen.tail = h
		seen.tailKnown = true
	}
	seen.status = status

	run.HasAgent = ps.HasAgent
	run.Status = status
	run.LastOutput = seen.lastOutput
	if status == "blocked" && tailErr == nil {
		run.Dialog = dialogFromTail(tail, info.Worktree)
	}
	return run, warnings, true
}

// observeManager updates the manager idle row and returns whether the manager
// is idle now. The idle start is the first tick that saw it idle and is reset
// as soon as it is not idle.
func (o *Observer) observeManager(ctx context.Context, now time.Time, warnings *[]string) bool {
	if o.manager == nil {
		return false
	}
	ps, configured, err := o.manager.State(ctx)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager pane: %v", err))
		o.managerIdleSince = time.Time{}
		return false
	}
	if !configured || !ps.Exists || !herdr.WaitsForInput(ps.Status) {
		o.managerIdleSince = time.Time{}
		return false
	}
	if o.managerIdleSince.IsZero() {
		o.managerIdleSince = now
	}
	return true
}

// observeManagerDialog reads the dialog of the MANAGER pane (D-98). Nothing is
// read unless the manager pane is blocked: the screen tail is taken only then,
// the way a run is observed, and turned into a question with dialogFromTail and
// no worktree. The architect pane is never asked for its state or its tail. A
// state error is a warning and reads as "not blocked"; an unreadable tail is
// reported to the executor, which fails closed.
func (o *Observer) observeManagerDialog(ctx context.Context, warnings *[]string) *ManagerDialog {
	if o.manager == nil || o.panes == nil {
		return nil
	}
	ps, configured, err := o.manager.State(ctx)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager dialog: %v", err))
		return nil
	}
	if !configured || !ps.Exists || ps.Status != "blocked" {
		return nil
	}
	pane, ok, err := o.manager.Pane()
	if err != nil || !ok || pane == "" {
		if err != nil {
			*warnings = append(*warnings, fmt.Sprintf("manager dialog pane: %v", err))
		}
		return nil
	}
	tail, err := o.panes.Tail(ctx, pane, tailLines)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager dialog pane %s: %v", pane, err))
		return &ManagerDialog{Pane: pane, ReadErr: err.Error()}
	}
	q := dialogFromTail(tail, "")
	return &ManagerDialog{Pane: pane, Question: q, TooLong: lastLines(tail, math.MaxInt32) != q.Text}
}

// observeOpenTasks counts the open tasks, warning instead of failing. The bool
// is false when the count is unknown (no source, or the read failed).
func (o *Observer) observeOpenTasks(warnings *[]string) (int, bool) {
	if o.tasks == nil {
		return 0, false
	}
	n, err := o.tasks.OpenTasks()
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("open tasks: %v", err))
		return 0, false
	}
	return n, true
}

// observeFinished reads the newest finished task and the finished task the
// manager was last nudged after (D-10). It fails closed: when the open-task
// count is unknown, or either read fails, the newest finished id is "" so row
// (f) with no open task cannot nudge on a guess.
func (o *Observer) observeFinished(openOK bool, warnings *[]string) (string, string) {
	if o.tasks == nil {
		return "", ""
	}
	newest, err := o.tasks.NewestFinished()
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("newest finished task: %v", err))
		return "", ""
	}
	nudged, err := o.tasks.NudgedAfter()
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager nudged-after: %v", err))
		return "", ""
	}
	if !openOK {
		return "", nudged
	}
	return newest, nudged
}

// hashTail hashes a pane tail, so an unchanged screen is cheap to compare.
func hashTail(tail string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(tail))
	return h.Sum64()
}

// reportRole maps a run role to the report role its report is filed under: a
// reviewer's report is tagged "reviewer", every other run's is the worker's.
func (o *Observer) reportRole(role string) string {
	if o.isReviewerRole(role) {
		return reviewerRole
	}
	return ""
}

// isReviewerRole reports whether role is a reviewer seat or the older role
// name "reviewer" that earlier ledgers stored.
func (o *Observer) isReviewerRole(role string) bool {
	return role == reviewerRole || o.reviewerSeats[role]
}

// WithRoles tells the observer the seat of the writer role and the names of
// every seat that reviews, which the caller reads from the project. It returns o.
func (o *Observer) WithRoles(writer string, reviewers ...string) *Observer {
	o.writerSeat = writer
	o.reviewerSeats = make(map[string]bool, len(reviewers))
	for _, n := range reviewers {
		if n != "" {
			o.reviewerSeats[n] = true
		}
	}
	return o
}

// reviewerActive reports whether another running run of the same task fills a
// reviewer role.
func (o *Observer) reviewerActive(info RunInfo, all []RunInfo) bool {
	for _, other := range all {
		if other.RunID != info.RunID && other.Task == info.Task && o.isReviewerRole(other.Role) {
			return true
		}
	}
	return false
}
