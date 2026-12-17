package loop

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// The apply trigger is the loop half of the design's A2 [arch] trigger: tasks
// run in parallel up to verification and then wait as "ready to apply", and
// apply runs one at a time, so the watchdog starts the apply of the OLDEST
// ready task when no apply holds the lock and the main checkout is clean
// (D-564 A2). A dry-run watchdog records the row below once per ready line and
// starts nothing:
//
//	would apply T-3 [dry-run]
//
// The trigger only starts. The started `anjir2 continue <task>` keeps its own
// checks: it takes the apply lock and runs flow's clean check under it, and
// again right before it writes. The probe here only keeps a start away from a
// checkout the trigger already sees dirty.

const (
	// applyLockKey is the repo-wide apply lock. It copies the key
	// internal/flow/apply.go claims, because the loop does not import flow.
	applyLockKey = "apply"
	// readyLinePrefix starts the line flow records when a task ends at the
	// ready stage and waits for a clean checkout (internal/flow/ready.go).
	readyLinePrefix = "ready: verified "
	// readyAnyPrefix starts any ready line, verified or held; the newest one
	// decides whether the task is a trigger candidate.
	readyAnyPrefix = "ready: "
	// wouldApplyPrefix starts the dry-run row of a ready task.
	wouldApplyPrefix = "would apply "
	// applyRetryAfter is how long a start keeps its task out of the trigger
	// while the start left no event of its own: a continue that keeps refusing
	// is not spawned every tick.
	applyRetryAfter = 5 * time.Minute
)

// ApplySource is the ledger the trigger reads and writes: the tasks, their
// events, the apply lock and the dry-run row. *ledger.Ledger satisfies it.
type ApplySource interface {
	Tasks() ([]ledger.Task, error)
	Events(task string) ([]ledger.Event, error)
	Setting(key string) (string, bool, error)
	AddEvent(task, kind, line string) error
}

// CheckoutProbe reports whether the main checkout has no change, untracked
// files included: the same rule flow's clean check uses.
type CheckoutProbe interface {
	Clean(ctx context.Context) (bool, error)
}

// ApplyStarter starts the detached `anjir2 continue <task>` of a ready task
// and returns once it started.
type ApplyStarter interface {
	StartApply(ctx context.Context, task string) error
}

// applyStart remembers a start: the newest event id the task had then, and
// when the start happened. It keeps a refusing continue from being spawned
// again before applyRetryAfter.
type applyStart struct {
	event int64
	at    time.Time
}

// ApplyTrigger starts the apply of one ready task per tick: the oldest one,
// the task whose newest ready line has the lowest event id, when no apply lock
// is held and the main checkout is clean. A held lock or a dirty checkout
// writes nothing and is tried again next tick. DryRun records the would-apply
// row instead and starts nothing. The zero value is not usable: Source,
// Checkout and Starter must be set.
type ApplyTrigger struct {
	Source   ApplySource
	Checkout CheckoutProbe
	Starter  ApplyStarter
	DryRun   bool
	started  map[string]applyStart
}

// applyCandidate is one ready task: the event id of its newest ready line,
// which ranks it, its newest event, and whether it already has a would-apply
// row for that line.
type applyCandidate struct {
	id       string
	lineID   int64
	lastID   int64
	wouldRow bool
}

// Tick starts the apply of the oldest ready task, or records the dry-run row
// for it, and reports whether a ready task waits for the trigger. A tick with
// no ready task reads nothing else and forgets every start.
func (a *ApplyTrigger) Tick(ctx context.Context, now time.Time) (waiting bool, err error) {
	tasks, err := a.Source.Tasks()
	if err != nil {
		return false, fmt.Errorf("read the tasks: %w", err)
	}
	ready := make([]string, 0, len(tasks))
	for _, task := range tasks {
		if task.Status == "ready" {
			ready = append(ready, task.ID)
		}
	}
	if len(ready) == 0 {
		a.started = nil
		return false, nil
	}
	for id := range a.started {
		if !slices.Contains(ready, id) {
			delete(a.started, id)
		}
	}
	cands := make([]applyCandidate, 0, len(ready))
	for _, id := range ready {
		events, err := a.Source.Events(id)
		if err != nil {
			return true, fmt.Errorf("read the events of %s: %w", id, err)
		}
		line, ok := newestReadyLine(events)
		if !ok {
			continue
		}
		cands = append(cands, applyCandidate{
			id:       id,
			lineID:   line.ID,
			lastID:   newestEventID(events),
			wouldRow: hasWouldApplyRow(events, id, line.ID),
		})
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].lineID < cands[j].lineID })
	chosen := -1
	for i, c := range cands {
		if a.inRetryWait(c, now) {
			continue
		}
		chosen = i
		break
	}
	if chosen < 0 {
		return true, nil
	}
	c := cands[chosen]

	// The lock, then the checkout: both quiet, both tried again next tick.
	value, ok, err := a.Source.Setting(applyLockKey)
	if err != nil {
		return true, fmt.Errorf("read the apply lock: %w", err)
	}
	if ok && lockHeld(value, now) {
		return true, nil
	}
	clean, err := a.Checkout.Clean(ctx)
	if err != nil {
		return true, fmt.Errorf("read the main checkout: %w", err)
	}
	if !clean {
		return true, nil
	}

	if a.DryRun {
		if c.wouldRow {
			return true, nil
		}
		if err := a.Source.AddEvent(c.id, "watchdog", withMarkers(wouldApplyPrefix+c.id, 0, true)); err != nil {
			return true, fmt.Errorf("record would apply %s: %w", c.id, err)
		}
		return true, nil
	}
	startErr := a.Starter.StartApply(ctx, c.id)
	if a.started == nil {
		a.started = make(map[string]applyStart)
	}
	a.started[c.id] = applyStart{event: c.lastID, at: now}
	if startErr != nil {
		return true, fmt.Errorf("start the apply of %s: %w", c.id, startErr)
	}
	return true, nil
}

// newestReadyLine returns the task's newest ready line: the newest merge event
// whose line starts with readyAnyPrefix. ok is true only when that line is a
// verified ready line; a newer held ready line excludes the task.
func newestReadyLine(events []ledger.Event) (ledger.Event, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		ev := events[i]
		if ev.Kind == "merge" && strings.HasPrefix(ev.Line, readyAnyPrefix) {
			if strings.HasPrefix(ev.Line, readyLinePrefix) {
				return ev, true
			}
			return ledger.Event{}, false
		}
	}
	return ledger.Event{}, false
}

// newestEventID returns the id of the task's last event, or 0 when it has
// none.
func newestEventID(events []ledger.Event) int64 {
	if len(events) == 0 {
		return 0
	}
	return events[len(events)-1].ID
}

// hasWouldApplyRow reports whether the task already has a would-apply row for
// this ready line, so dry run writes one row per ready line and not one per
// tick.
func hasWouldApplyRow(events []ledger.Event, id string, lineID int64) bool {
	want := wouldApplyPrefix + id
	for _, ev := range events {
		if ev.Kind != "watchdog" || ev.ID <= lineID {
			continue
		}
		if watchdog.StripMarkers(ev.Line) == want {
			return true
		}
	}
	return false
}

// inRetryWait reports whether a start of this task is still fresh: the task's
// newest event is the one the start saw and applyRetryAfter has not passed. A
// start that the continue answered with a new event may start again on the
// next tick.
func (a *ApplyTrigger) inRetryWait(c applyCandidate, now time.Time) bool {
	prev, ok := a.started[c.id]
	if !ok || prev.event != c.lastID {
		return false
	}
	return now.Sub(prev.at) < applyRetryAfter
}

// lockHeld reports whether the apply lock value is unexpired. The value is
// "<unix expiry>:<owner>"; a value that does not parse counts as free, as
// Claim's own statement treats it.
func lockHeld(value string, now time.Time) bool {
	head, _, ok := strings.Cut(value, ":")
	if !ok {
		return false
	}
	expiry, err := strconv.ParseInt(head, 10, 64)
	if err != nil {
		return false
	}
	return expiry > now.Unix()
}
