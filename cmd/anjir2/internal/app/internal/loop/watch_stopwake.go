package loop

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/inputline"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// managerWokenSinceKey holds the STOPWAKE wake state of one idle episode:
// "<RFC3339 period>|<attempts>|<RFC3339 last wake row>|<RFC3339 exhausted
// escalate or empty>". The observer reads it; the wake executor writes it
// (landing with C5). A mark of another episode is not this one's.
const managerWokenSinceKey = "manager.woken-since"

// parseWakeMark reads a stored mark for one episode. Mark times are whole
// seconds from ledger rows (the contract C5's writer keeps), so the period
// matches the episode start truncated to seconds. ok is false when the value
// is unset, malformed (any field: never a silent "no escalate"), or from
// another episode.
func parseWakeMark(value string, episodeStart time.Time) (attempts int, last time.Time, ok bool) {
	f := strings.Split(value, "|")
	if len(f) != 4 {
		return 0, time.Time{}, false
	}
	p, err := time.Parse(time.RFC3339, f[0])
	if err != nil || !p.Equal(episodeStart.Truncate(time.Second)) {
		return 0, time.Time{}, false
	}
	if attempts, err = strconv.Atoi(f[1]); err != nil || attempts < 0 {
		return 0, time.Time{}, false
	}
	if f[2] != "" {
		if last, err = time.Parse(time.RFC3339, f[2]); err != nil {
			return 0, time.Time{}, false
		}
	}
	if f[3] != "" {
		if _, err = time.Parse(time.RFC3339, f[3]); err != nil {
			return 0, time.Time{}, false
		}
	}
	return attempts, last, true
}

// wakeRowSource is the optional recount read of the taskless history, like the
// taskLookup of watch_wait.go. The source answers the plain question "which
// taskless watchdog rows exist at or after since"; WHICH of them are wake
// rows is the filter below, so the wake semantics stay in the wake file.
type wakeRowSource interface {
	WakeRowsSince(since time.Time) ([]ledger.Event, error)
}

// wakeRows filters the taskless rows to the wake lines and computes the
// episode state under the architect's row contract (T-1304 finding 5): a
// record-first "manager-wake <pane> ..." row is provisional until the Prompt
// outcome, and a "manager-wake-failed <pane>: " sibling cancels exactly one
// as-yet-unmatched provisional row of that pane — the scan pairs the nearest
// earlier one because the rows arrive in ledger ID order, the order Events
// answers them in. A matched pair spends zero attempts and still dates last
// at the failure row, so failed attempts keep pacing; an unmatched
// provisional row counts conservatively as accepted, because a crash before
// the outcome is unknowable. A pane with nothing left to cancel cancels
// nothing, so the count never goes below zero. A row with an unparseable
// time is an error: the wake state then reads unknown, never partial.
func wakeRows(events []ledger.Event) (attempts int, last time.Time, err error) {
	unmatched := map[string]int{}
	for _, ev := range events {
		pane, wake := eventPane(ev.Line, watchdog.EventManagerWake)
		if !wake {
			pane, wake = eventPane(ev.Line, watchdog.EventManagerWake+"-failed")
			if !wake {
				continue
			}
			// The failed shape glues the ": " separator to the pane field.
			pane = strings.TrimSuffix(pane, ":")
			if unmatched[pane] > 0 {
				unmatched[pane]--
			}
		} else {
			unmatched[pane]++
		}
		t, perr := time.Parse(time.RFC3339, ev.Time)
		if perr != nil {
			return 0, time.Time{}, fmt.Errorf("event %d time %q: %w", ev.ID, ev.Time, perr)
		}
		if t.After(last) {
			last = t
		}
	}
	for _, n := range unmatched {
		attempts += n
	}
	return attempts, last, nil
}

// stopWakeFacts are the observer's STOPWAKE facts for one tick (GitHub #61
// stage 2). setWake is true only when every read behind the wake facts stood.
type stopWakeFacts struct {
	activeTasks int // open+working+review+ready, -1 = unknown
	blocked     string
	apiError    bool
	period      time.Time
	wakes       int
	lastWake    time.Time
	setWake     bool
}

// WithStopWake arms the STOPWAKE observer facts: the per-repo threshold and
// attempt cap, the blocked and api-error facts, and the episode's wake state
// (mark and taskless wake rows, reconciled below). A non-positive after turns
// the step off. It returns o. Nothing calls it before the watchdogLoop wiring
// (C5), so this ticket changes no production behaviour.
func (o *Observer) WithStopWake(after time.Duration, retries int) *Observer {
	o.stopWakeAfter = after
	o.stopWakeRetries = retries
	return o
}

// observeStopWake reads this tick's wake facts after observeFinished and
// before observeWait, so observeWait sees this tick's blocked line. Every
// failing read holds the wake row (fail closed) and warns; nothing is carried
// across ticks.
func (o *Observer) observeStopWake(ctx context.Context, managerIdle bool, warnings *[]string) stopWakeFacts {
	f := stopWakeFacts{activeTasks: -1}
	if o.stopWakeAfter <= 0 || o.tasks == nil || o.idle == nil {
		return f
	}
	a := o.idle
	a.blocked = ""
	active, err := o.tasks.ActiveTasks()
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("active tasks: %v", err))
		return f
	}
	f.activeTasks = active
	if !managerIdle || active <= 0 || o.manager == nil || o.panes == nil {
		return f
	}
	pane, named, err := o.manager.Pane()
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager wake pane: %v", err))
		return f
	}
	if named {
		// One tail read per tick, parsed fresh: a blocked fact means readable
		// in the last 40 lines NOW; the hold ends when the block leaves the
		// window (D-2829 correction 2).
		tail, err := o.panes.Tail(ctx, pane, tailLines)
		if err != nil {
			*warnings = append(*warnings, fmt.Sprintf("manager wake tail %s: %v", pane, err))
			return f
		}
		if cause, _, _, ok := board.ParseBlocked(inputline.Plain(tail)); ok {
			f.blocked = board.BlockedLine(cause)
		}
	}
	a.blocked = f.blocked
	label, _, err := a.settings.Setting("seat." + a.managerSeat + ".api-error")
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager api-error: %v", err))
		return f
	}
	// #60 seat data (apiErrorKey of package seat): a non-empty label,
	// transient included, holds the wake.
	f.apiError = label != ""
	// The one clock for the episode (D-2833 finding 2): the later of the idle
	// start and the last live run, mirroring watchdog.managerIdleStart, so a
	// ticket becoming ready after the manager idled is due at once.
	f.period = o.managerIdleSince
	if o.lastRunLive.After(f.period) {
		f.period = o.lastRunLive
	}
	value, _, err := a.settings.Setting(managerWokenSinceKey)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager woken-since: %v", err))
		return f
	}
	mkA, mkL, mOk := parseWakeMark(value, f.period)
	src, has := o.events.(wakeRowSource)
	if !has {
		// A wake state that cannot be verified is an unknown wake state:
		// hold, and never arm a first attempt off a zero nobody looked up.
		*warnings = append(*warnings, "manager wake rows: no recount source")
		return f
	}
	// A failed history read or row-time parse holds the wake, even with a
	// usable mark (the T-1303 follow-up ruling): a stale same-episode mark
	// must not re-offer an attempt whose newer rows cannot be reverified.
	events, err := src.WakeRowsSince(f.period)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager wake rows: %v", err))
		return f
	}
	attempts, last, err := wakeRows(events)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager wake rows: %v", err))
		return f
	}
	// Reconcile every tick, mark and history apart: the higher attempt count
	// and the newer row time win, so a mark whose update failed is corrected
	// by the rows the ledger holds.
	f.wakes, f.lastWake = attempts, last
	if mOk {
		if mkA > f.wakes {
			f.wakes = mkA
		}
		if mkL.After(f.lastWake) {
			f.lastWake = mkL
		}
	}
	f.setWake = true
	return f
}
