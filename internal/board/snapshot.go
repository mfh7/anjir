package board

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/seatbg"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// ledgerRel is the ledger's place under a repository root.
var ledgerRel = filepath.Join(config.StateDir, "ledger.db")

const (
	// doneLimit is how many finished tasks the DONE group keeps.
	doneLimit = 5
	// activityKeep bounds the events kept in a snapshot; the ledger line of a
	// frame shows fewer.
	activityKeep = 200
)

// Group names, in board order. Queued tasks are not shown: anjir2 has no queue.
const (
	GroupNeeds   = "NEEDS YOU"
	GroupWorking = "WORKING"
	// GroupReady holds the tasks that passed verification and wait for a clean
	// checkout to apply onto. No frame draws this name either.
	GroupReady  = "READY"
	GroupDone   = "DONE"
	GroupClosed = "CLOSED"
	// GroupFlowLast names the three newest finished tasks of an idle board. No
	// frame draws this name; the tasks are in Snapshot.FlowLast.
	GroupFlowLast = "FLOW (last 3)"
)

// flowLastCount is how many finished tasks the FlowLast group shows.
const flowLastCount = 3

// Item is one task as the board shows it.
type Item struct {
	ID, Title, Tier, Status string
	// Run is "<seat> <harness> / <model>" of the running run, else of the last
	// run; empty when the task has no run yet.
	Run string
	// Created and Finished are zero when the ledger has no value.
	Created, Finished time.Time
	// Line is the latest event, or for a stopped task the escalate line or the
	// stop reason: what the task waits for.
	Line Line
	// ReadyLine is the newest merge event line that starts "ready: ", whether
	// verified or held; empty when the task has none. Held draw rows read it,
	// so a later event cannot hide the ready line.
	ReadyLine string
	// Stages holds the stage list for this task (write, test, review, land, ...).
	Stages []Stage
	// Brief is the task's brief round; its Name is empty when the task had none.
	// It is no stage of Stages, so no grid column holds it today.
	Brief Stage
	// BriefRounds is the goal's blocked brief rounds as one sentence, set only
	// for a task that waits in its brief round; empty for every other task.
	BriefRounds string
	// Lanes is the task's lane chain, oldest first (see LaneChain).
	Lanes []LaneHop
	// Apply is the text of the task's newest "apply: onto " dispatch line
	// (internal/flow/apply.go:112); empty when it has none.
	Apply string
	// Stop is why the task waits for the user; the zero Stop for every task
	// that does not (see stopOf).
	Stop Stop
	// Route is the line of a stopped task's route event ("D-<id>: <answer>")
	// when that event is the task's newest: the stop has a route and waits for
	// the manager, not the user, so it is in WORKING. Empty for every other
	// task.
	Route string
	// Odd is the newest odd behaviour the watchdog saw in the pane of the
	// task's running run; the zero OddMark for every task without one (see
	// oddMarkOf).
	Odd OddMark
}

// Line is one event line: its kind and its text.
type Line struct{ Kind, Text string }

// Group is one board group, in the order of its items.
type Group struct {
	Name  string
	Items []Item
	// Waits are rows of the group that belong to no task: in NEEDS YOU, a seat
	// whose pane holds a dialog that waits for the user (see seatWaits).
	Waits []Line
}

// Entry is one event of a task, for the board's ledger line.
type Entry struct {
	Time time.Time
	Task string
	Kind string
	Line string
}

// Snapshot is the board's state at one read of the ledger.
type Snapshot struct {
	Repo string
	// Empty is true when the repository has no tasks yet or no ledger.
	Empty bool
	// Err is a read error, shown in place of the groups.
	Err string
	// Groups holds NEEDS YOU, WORKING, READY, DONE, then CLOSED. No frame draws
	// a group heading: the first three are the task rows, the last two the
	// landed line.
	Groups []Group
	// FlowLast is the three newest finished tasks (done or closed), newest
	// first, with their final stages. It is set only when no task is active
	// (NEEDS YOU and WORKING are both empty); both layouts draw them as the
	// dimmed task rows of an idle board, and the landed line leaves them out.
	FlowLast []Item
	// Activity is the events of every task, oldest first.
	Activity []Entry
	// Watchdog is the status line at the bottom of the frame, read from the
	// ledger settings the watchdog writes. The zero value has no line.
	Watchdog watchdogstate.Watchdog
	// WatchdogState is the watchdog the line above was made from: the header
	// reads its heartbeat age and liveness.
	WatchdogState watchdogstate.WatchdogState
	// Team is the list of team members (manager, architect, running agents,
	// idle seats). Empty when no herdr probe is available.
	Team   []Member
	Header Header // the data of the header line (see header.go)
	// Providers is the state of every model with a run started today or a run
	// still running, sorted by model (see providersOf).
	Providers []Provider
	// Usage is the quota lines of the last finished read of Options.Usage,
	// read only while Providers is not empty; nil when none finished.
	Usage []quota.Line
	// OffHours holds one entry per model of Options.Models with a non-empty
	// not_during, sorted by model, whether or not the model ran today. Empty
	// when no model has a window.
	OffHours []OffHours
	// LandedToday is the number of tasks that landed since local midnight, from
	// the merge events whose line starts "landed ".
	LandedToday int
	// Landed is the newest landings, newest first, at most landedLimit (see
	// landingsOf).
	Landed []Landing
	// History is every landing, newest first (see allLandings); Landed is its
	// head. The board's history view lists it.
	History []Landing
	// Relaunched is the relaunch of each task of Landed that answered the
	// blocking brief gaps of a closed task, in Landed's order; read only with
	// a ledger (see relaunchesOf).
	Relaunched []Relaunch
	// Questions are the open decisions, one line each (see QuestionLines).
	Questions []string
	// Asked is when each question in Questions was asked, index for index;
	// empty when there is no open decision.
	Asked []time.Time
	// Details is the details text of each question in Questions, index for
	// index, the text as stored (line breaks kept), "" for a question without
	// details; empty when there is no open decision.
	Details []string
	// SeatOdd is the newest real odd-output row of each seat pane within
	// seatOddShowFor, the manager first, then the architect, then any other
	// seat by name (see loadSeatOdd).
	SeatOdd []SeatOdd
	// ApplyLock is the owner of the repo's apply lock while its claim holds,
	// "" when the lock is free (see applyLockOwner).
	ApplyLock string
}

// Options configures how LoadWith reads the ledger.
type Options struct {
	// Probe reads pane states for the seat strip. Nil means no herdr.
	Probe PaneProbe
	// Now sets the time for the snapshot. Zero means time.Now().
	Now time.Time
	// Header reads git and disk for the header line, at most every few seconds
	// (see HeaderCache). Nil means no git and no disk fields.
	Header *HeaderCache
	// Models is the project's [models] tables, for the providers' caps and
	// their not_during windows. Nil means no cap and no window.
	Models map[string]config.ModelOverride
	// Usage reads the quota usage for the providers box (see UsageCache). Nil
	// means no usage.
	Usage *UsageCache
}

// Load reads the repository's ledger read-only and builds the snapshot. A
// missing ledger is an empty board, not an error; the file is never created.
func Load(repo string) (Snapshot, error) {
	return LoadWith(repo, Options{})
}

// LoadWith reads the repository's ledger read-only and builds the snapshot
// with the given options. A missing ledger is an empty board, not an error;
// the file is never created.
func LoadWith(repo string, opts Options) (Snapshot, error) {
	snap := Snapshot{Repo: repo, Empty: true}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	opts.Now = now
	path := filepath.Join(repo, ledgerRel)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		snap.Watchdog = watchdogstate.WatchdogState{}.Status(now)
		snap.Header = loadHeader(repo, snap.Header, opts)
		return snap, nil
	}
	l, err := ledger.OpenReadOnly(path)
	if err != nil {
		snap.Watchdog = watchdogstate.WatchdogState{}.Status(now)
		snap.Header = loadHeader(repo, snap.Header, opts)
		return snap, err
	}
	defer l.Close()
	tasks, err := l.Tasks()
	if err != nil {
		return snap, err
	}
	runs := make(map[string][]ledger.Run, len(tasks))
	events := make(map[string][]ledger.Event, len(tasks))
	for _, t := range tasks {
		if runs[t.ID], err = l.Runs(t.ID); err != nil {
			return snap, err
		}
		if events[t.ID], err = l.Events(t.ID); err != nil {
			return snap, err
		}
	}
	snap = buildWith(repo, tasks, runs, events, l, opts)
	snap.WatchdogState = watchdogstate.ReadWatchdog(l, now, stallFor(repo))
	snap.Watchdog = snap.WatchdogState.Status(now)
	snap.Header = loadHeader(repo, snap.Header, opts)
	return snap, nil
}

// stallFor is the repository's stall bound, from the project config. A config
// that cannot be read leaves the default ten minutes. Unknown-key warnings are
// dropped: the board redraws and its header has no slot for them.
func stallFor(repo string) time.Duration {
	p, _, err := config.LoadForRead(repo)
	if err != nil {
		return 0
	}
	return time.Duration(p.StallAfterMinutes) * time.Minute
}

// Build groups the tasks and collects the events of the ledger line; it is pure.
func Build(repo string, tasks []ledger.Task, runs map[string][]ledger.Run, events map[string][]ledger.Event) Snapshot {
	return buildWith(repo, tasks, runs, events, nil, Options{})
}

// buildWith is like build but with options for the probe and settings.
func buildWith(repo string, tasks []ledger.Task, runs map[string][]ledger.Run, events map[string][]ledger.Event, l *ledger.Ledger, opts Options) Snapshot {
	snap := Snapshot{Repo: repo, Empty: len(tasks) == 0}
	slices.SortStableFunc(tasks, func(a, b ledger.Task) int { return IDCmp(a.ID, b.ID) })
	var needs, working, ready, done, closed []Item
	for _, t := range tasks {
		it := item(t, runs[t.ID], events[t.ID])
		switch t.Status {
		case "stopped":
			if it.Route != "" {
				working = append(working, it)
				break
			}
			if it.Brief.State == StateFailed {
				rounds, _ := ledger.BlockedBriefRounds(tasks, it.Title, it.ID, func(id string) ([]ledger.Event, error) {
					return events[id], nil
				})
				it.BriefRounds = ledger.BriefRoundsText(rounds)
			}
			needs = append(needs, it)
		case "open", "working", "review":
			if it.Line.Kind == kindAPIBlock {
				needs = append(needs, it)
				break
			}
			working = append(working, it)
		case "ready":
			ready = append(ready, it)
		case "done":
			done = append(done, it)
		case "closed":
			closed = append(closed, it)
		}
	}
	snap.Groups = []Group{
		{Name: GroupNeeds, Items: needs},
		{Name: GroupWorking, Items: working},
		{Name: GroupReady, Items: ready},
		{Name: GroupDone, Items: lastFinished(done, doneLimit)},
		{Name: GroupClosed, Items: lastFinished(closed, doneLimit)},
	}
	if len(needs) == 0 && len(working) == 0 {
		snap.FlowLast = newestFinished(slices.Concat(done, closed), flowLastCount)
	}
	snap.Activity = activity(tasks, events)
	snap.Header.Test = lastLandedTest(tasks, events)
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	snap.LandedToday = landedToday(events, now)
	snap.History = allLandings(tasks, events)
	snap.Landed = snap.History[:min(len(snap.History), landedLimit)]
	var (
		settings   quota.Settings
		settingsOK bool
	)
	if opts.Usage != nil && hasUsedModels(runs, now) {
		snap.Usage, settings, settingsOK = opts.Usage.result(now)
	}
	snap.Providers = providersOf(runs, events, snap.Usage, now)
	capProviders(snap.Providers, opts.Models)
	if settingsOK {
		markNoTable(snap.Providers, settings)
	}
	snap.OffHours = offHoursOf(opts.Models)

	// Build the team from the ledger (always), plus the probe for the manager and architect states
	if l != nil {
		roles := rolesOf(teamProject(repo))
		snap.Team = buildTeamSection(repo, l, tasks, runs, opts.Probe, now)
		snap.Questions, snap.Asked, snap.Details = loadQuestions(l)
		snap.SeatOdd = loadSeatOdd(l, roles, now)
		snap.ApplyLock = loadApplyLock(l, now)
		snap.Relaunched = relaunchesOf(l, tasks, snap.Landed)
		if waits := seatWaits(l, snap.Team, now); len(waits) > 0 {
			snap.Groups[0].Waits = waits
			snap.Empty = false
		}
	}

	return snap
}

// item makes one task's row from its ledger rows.
func item(t ledger.Task, runs []ledger.Run, events []ledger.Event) Item {
	it := Item{
		ID:        t.ID,
		Title:     t.Title, // Keep full title; render cuts later
		Tier:      t.Tier,
		Status:    t.Status,
		Run:       runText(runs),
		Created:   parseTime(t.CreatedAt),
		Line:      latestLine(events),
		ReadyLine: newestReadyLine(events),
		Stages:    Stages(t.Tier, t.Status, events),
		Lanes:     LaneChain(events),
		Apply:     applyLine(events),
		Stop:      stopOf(t.Status, runs, events),
		Odd:       oddMarkOf(t.Status, runs, events),
	}
	it.Brief, _ = BriefStage(t.Status, events)
	if t.FinishedAt.Valid {
		it.Finished = parseTime(t.FinishedAt.String)
	}
	switch t.Status {
	case "open", "working", "review":
		if l, ok := apiBlockLine(events); ok {
			it.Line = l
		}
	case "stopped":
		it.Line = withCause(waitLine(runs, events), events)
		it.Route = routeOf(events)
	case "closed":
		it.Line = closeLine(events)
	}
	return it
}

// runText is the seat, harness and model of the running run, else of the last
// run. Runs are in id order, so the last matching one is the latest.
func runText(runs []ledger.Run) string {
	if len(runs) == 0 {
		return ""
	}
	pick := runs[len(runs)-1]
	for _, r := range runs {
		if r.Status == "running" {
			pick = r
		}
	}
	return pick.Role + " " + pick.Harness + " / " + pick.Model
}

// latestLine is the newest event of a task, or the zero Line. A reap or scratch
// line (a watchdog event starting "reap: " or "scratch: ") is skipped so it
// cannot hide the event before it; a task with only those lines has the zero
// Line.
func latestLine(events []ledger.Event) Line {
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		if e.Kind == "watchdog" && (strings.HasPrefix(e.Line, "reap: ") || strings.HasPrefix(e.Line, "scratch: ")) {
			continue
		}
		return Line{Kind: e.Kind, Text: e.Line}
	}
	return Line{}
}

// Ready-line prefixes written by internal/flow/ready.go. These are local
// copies; internal/board must not import internal/flow.
const (
	// readyLinePrefix starts any ready line, verified or held.
	readyLinePrefix = "ready: "
	// heldReadyPrefix starts the line of a held task that waits for continue.
	heldReadyPrefix = "ready: held "
)

// newestReadyLine is the line of the task's newest merge event that starts
// readyLinePrefix, whether verified or held; "" when it has none.
func newestReadyLine(events []ledger.Event) string {
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		if e.Kind == "merge" && strings.HasPrefix(e.Line, readyLinePrefix) {
			return e.Line
		}
	}
	return ""
}

// kindRoute is the event an answered decision with --task records on the
// stopped task it routes.
const kindRoute = "route"

// routeOf is the line of the task's newest event when that event is a route,
// else "": any event after the route, a new stop among them, puts the stop
// back in NEEDS YOU. A watchdog scratch line is skipped so a removed leftover
// folder does not answer a stop.
func routeOf(events []ledger.Event) string {
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		if e.Kind == "watchdog" && strings.HasPrefix(e.Line, "scratch: ") {
			continue
		}
		if e.Kind != kindRoute {
			return ""
		}
		return e.Line
	}
	return ""
}

// Event kinds of a stretch where the agent waits on a Claude API error.
const (
	kindAPIBlock = "api-block"
	kindAPIClear = "api-clear"
)

// apiBlockLine is the newest api-block event of a task when no api-clear
// follows it: the task waits for the user on an API error.
func apiBlockLine(events []ledger.Event) (Line, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		switch events[i].Kind {
		case kindAPIBlock:
			return Line{Kind: kindAPIBlock, Text: events[i].Line}, true
		case kindAPIClear:
			return Line{}, false
		}
	}
	return Line{}, false
}

// waitLine says why a stopped task waits for the user: its last escalate
// line, else the last run's reason, else a plain "stopped".
func waitLine(runs []ledger.Run, events []ledger.Event) Line {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == "escalate" {
			return Line{Kind: "escalate", Text: events[i].Line}
		}
	}
	for i := len(runs) - 1; i >= 0; i-- {
		if runs[i].Reason.Valid && runs[i].Reason.String != "" {
			return Line{Kind: "stopped", Text: runs[i].Reason.String}
		}
	}
	return Line{Kind: "stopped", Text: "stopped"}
}

// closeLine says why a task was closed: its close event line, or "closed".
func closeLine(events []ledger.Event) Line {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == "close" {
			return Line{Kind: "close", Text: events[i].Line}
		}
	}
	return Line{Kind: "close", Text: "closed"}
}

// lastFinished keeps the n most recently finished items and returns them in
// id order.
func lastFinished(items []Item, n int) []Item {
	sorted := slices.Clone(items)
	slices.SortStableFunc(sorted, func(a, b Item) int {
		if c := a.Finished.Compare(b.Finished); c != 0 {
			return c
		}
		return IDCmp(a.ID, b.ID)
	})
	sorted = sorted[max(len(sorted)-n, 0):]
	slices.SortStableFunc(sorted, func(a, b Item) int { return IDCmp(a.ID, b.ID) })
	return sorted
}

// newestFinished is the n finished items with the latest end time, newest
// first. The end time is Finished, else Created; ties go to the higher id.
func newestFinished(items []Item, n int) []Item {
	end := func(it Item) time.Time {
		if it.Finished.IsZero() {
			return it.Created
		}
		return it.Finished
	}
	sorted := slices.Clone(items)
	slices.SortStableFunc(sorted, func(a, b Item) int {
		if c := end(b).Compare(end(a)); c != 0 {
			return c
		}
		return IDCmp(b.ID, a.ID)
	})
	return sorted[:min(n, len(sorted))]
}

// activity merges the events of all tasks in id order (ids are global, so
// that is the order they happened) and keeps the newest activityKeep.
func activity(tasks []ledger.Task, events map[string][]ledger.Event) []Entry {
	var all []ledger.Event
	for _, t := range tasks {
		all = append(all, events[t.ID]...)
	}
	slices.SortStableFunc(all, func(a, b ledger.Event) int { return cmp.Compare(a.ID, b.ID) })
	all = all[max(len(all)-activityKeep, 0):]
	out := make([]Entry, 0, len(all))
	for _, e := range all {
		out = append(out, Entry{Time: parseTime(e.Time), Task: e.Task, Kind: e.Kind, Line: e.Line})
	}
	return out
}

// IDCmp orders task ids T-n by n, so T-2 comes before T-10. Ids that are not
// T-n compare as text.
func IDCmp(a, b string) int {
	na, errA := strconv.Atoi(strings.TrimPrefix(a, "T-"))
	nb, errB := strconv.Atoi(strings.TrimPrefix(b, "T-"))
	if errA != nil || errB != nil {
		return strings.Compare(a, b)
	}
	return cmp.Compare(na, nb)
}

// parseTime reads a ledger timestamp; zero when it cannot.
func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// teamActors maps each model to its actor's name, from the project config. A
// config that cannot be loaded, or has no actors, gives no names.
func teamActors(p config.Project) map[string]string {
	return actorsByModel(p.Actors)
}

// teamProject is the project config of repo, or the zero project (the built-in
// roles) when it cannot be read.
func teamProject(repo string) config.Project {
	p, _, err := config.LoadForRead(repo)
	if err != nil {
		return config.Project{}
	}
	return p
}

// buildTeamSection builds the board's team from ledger settings, running runs,
// and probe results. The actor names come from the project config of repo.
func buildTeamSection(repo string, l *ledger.Ledger, tasks []ledger.Task, runs map[string][]ledger.Run, probe PaneProbe, now time.Time) []Member {
	ctx := context.Background()
	p := teamProject(repo)
	roles := rolesOf(p)

	settings := make(map[string]string)
	keys := []string{"manager.pane", "architect.pane", ActivityKey("manager"), ActivityKey("architect"), refreshUnmeasuredKey(RoleManager), refreshUnmeasuredKey(RoleArchitect)}
	for _, seat := range []string{roles.Manager, roles.Architect} {
		keys = append(keys, "seat."+seat+".observed-model", "seat."+seat+".model", seatbg.Key(seat), seatbg.WhatKey(seat), "seat."+seat+".api-error")
	}
	for _, seat := range []string{roles.Writer, roles.Reviewer} {
		keys = append(keys, "seat."+seat+".harness", "seat."+seat+".model")
	}
	for _, key := range keys {
		if val, ok, _ := l.Setting(key); ok {
			settings[key] = val
		}
	}

	// Collect running runs
	var runningRuns []runInfo
	for _, t := range tasks {
		for _, r := range runs[t.ID] {
			if r.Status == "running" {
				var actor string
				if r.Actor.Valid {
					actor = r.Actor.String
				}
				runningRuns = append(runningRuns, runInfo{
					ID:      r.ID,
					Task:    r.Task,
					Role:    r.Role,
					Harness: r.Harness,
					Model:   r.Model,
					Actor:   actor,
					Pane:    r.Pane,
				})
			}
		}
	}
	// Sort by run ID
	slices.SortStableFunc(runningRuns, func(a, b runInfo) int {
		return int(a.ID - b.ID)
	})

	// Probe panes: manager and architect panes only, at most once each
	probeResults := make(map[string]PaneStatus)
	probed := make(map[string]bool)
	for _, key := range []string{"manager.pane", "architect.pane"} {
		pane := settings[key]
		if pane == "" || probed[pane] {
			continue
		}
		probed[pane] = true
		if st, err := probePane(ctx, probe, pane); err == nil {
			probeResults[pane] = st
		}
	}

	return buildTeam(settings, runningRuns, probeResults, teamActors(p), roles, now)
}

// seatWaits is one NEEDS YOU row for each seat (manager, then architect) whose
// pane herdr reports blocked: its agent waits on a dialog that only the user can
// answer, the rule of the watchdog's seat notice. A queued message alone adds no
// row, because the watchdog delivers it to a busy seat when its turn ends. The
// row names the pane and, while messages wait for it, their count and the age of
// the oldest by queue time, not by id, since two processes may enqueue out of
// order. Only reads: a seat whose pane is unknown adds nothing, and a failed
// queue read leaves the queue part out.
func seatWaits(l *ledger.Ledger, team []Member, now time.Time) []Line {
	var waits []Line
	for _, m := range team {
		if (m.Role != RoleManager && m.Role != RoleArchitect) || m.State != "blocked" || m.Pane == "" {
			continue
		}
		text := m.Seat + " waits for the user: a dialog is open in pane " + m.Pane + "; answer it there"
		if msgs, err := l.PendingPaneMessages(m.Pane); err == nil && len(msgs) > 0 {
			oldest := msgs[0].QueuedAt
			for _, msg := range msgs[1:] {
				if msg.QueuedAt.Before(oldest) {
					oldest = msg.QueuedAt
				}
			}
			text += " · " + queuedText(len(msgs), now.Sub(oldest))
		}
		waits = append(waits, Line{Kind: "escalate", Text: text})
	}
	return waits
}

// queuedText is the queue part of a seat wait: "1 queued message, oldest 3m"
// with the age in whole minutes under an hour and in whole hours from there.
func queuedText(n int, age time.Duration) string {
	word := "messages"
	if n == 1 {
		word = "message"
	}
	age = max(age, 0)
	oldest := fmt.Sprintf("%dm", int(age/time.Minute))
	if age >= time.Hour {
		oldest = fmt.Sprintf("%dh", int(age/time.Hour))
	}
	return fmt.Sprintf("%d queued %s, oldest %s", n, word, oldest)
}
