package loop

import (
	"context"
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/inputline"
)

// stopWakeFacts are the observer's STOPWAKE facts for one tick (GitHub #61
// stage 2). setWake is true only when every read behind the wake facts stood.
type stopWakeFacts struct {
	activeTasks int // open+working+review+ready, -1 = unknown
	blocked     string
	apiError    bool
	period      time.Time
	setWake     bool
}

// WithStopWake arms the STOPWAKE observer facts with the per-repo threshold
// and attempt cap. A non-positive after turns the step off. It returns o.
// The wake ATTEMPT state (the mark, the row recount, the pacing clock) lands
// with the next wiring ticket: until it does every wake fact reads "no wake
// yet", and the attempt count stays zero. Nothing arms this setter before the
// watchdogLoop wiring (C5), so the interim state is inert in production.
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
	f.setWake = true
	return f
}
