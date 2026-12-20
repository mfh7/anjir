package loop

import (
	"context"
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/seatbg"
)

// The all-idle row (D-165, D-170). With no open task, when the manager, the
// architect (when its pane is set) and every worker pane are idle in herdr and
// no seat waits for a background job, everything is idle and the manager is
// nudged once per period. The state must hold on two ticks in a row; the first
// tick only remembers it. Only the pane status is read, never a screen.

// idleSettings is the ledger the all-idle row reads the architect pane, the seat
// background settings and manager.nudged-idle from, and clears the last one with.
// *ledger.Ledger satisfies it.
type idleSettings interface {
	Setting(key string) (string, bool, error)
	SetSetting(key, value string) error
}

// allIdle is the observer's memory of the all-idle row: how many ticks in a row
// saw everything idle, and the first of them, which dates the period.
type allIdle struct {
	settings      idleSettings
	architectKey  string
	managerSeat   string
	architectSeat string
	// architectHome resolves the shared home repository's architect pane when
	// this repository's own architect.pane is empty; nil means there is none.
	architectHome func(ctx context.Context) (pane string, err error)

	ticks int
	// start is the first tick of the period, all idle or held; a held tick
	// keeps it, so focus flapping does not renew the period.
	start time.Time
	// wait is the idle-period memory of the manager with an open task (watch_wait.go).
	wait managerWait
	// blocked is this tick's board manager line for a readable TERHALANG
	// block (STOPWAKE, watch_stopwake.go); "" when none, never carried.
	blocked string
}

// idleFacts are what the tick already knows and the all-idle row reuses.
type idleFacts struct {
	runs      []watchdog.Run
	openTasks int
	openOK    bool
	// activeTasks is open+working+review+ready for this tick, -1 = unknown
	// (STOPWAKE). Unknown restores watch_wait.go's pre-stage-2 path.
	activeTasks int
}

// idleVerdict is what a tick says about "everything is idle". A read that
// fails is unknown, never idle, and never proves somebody works.
type idleVerdict int

const (
	idleUnknown idleVerdict = iota
	idleBusy
	idleAll
	// idleHeld is everything idle with the nudge held (watch_allidle_hold.go):
	// not busy, not idle.
	idleHeld
)

// WithAllIdle turns on the all-idle row. settings is the ledger, architectKey the
// setting that names the architect pane, and managerSeat and architectSeat the
// seats whose background settings count. It returns o.
func (o *Observer) WithAllIdle(settings idleSettings, architectKey, managerSeat, architectSeat string) *Observer {
	o.idle = &allIdle{settings: settings, architectKey: architectKey, managerSeat: managerSeat, architectSeat: architectSeat}
	return o
}

// WithArchitectHome gives the all-idle row the per-tick resolver of the shared
// home repository's architect pane. It is consulted only when this
// repository's own architect.pane is empty. An empty pane with a nil error
// means the home names no architect pane; an error is unknown (fail closed).
// When o has no all-idle row it changes nothing. It returns o.
func (o *Observer) WithArchitectHome(read func(ctx context.Context) (pane string, err error)) *Observer {
	if o.idle != nil {
		o.idle.architectHome = read
	}
	return o
}

// observeAllIdle updates the all-idle memory for this tick. It returns the start
// of the current period when it is not nudged yet, and the same start as due
// once the state held for two ticks; both are zero otherwise. A tick that sees
// somebody work empties manager.nudged-idle, so the next period nudges again.
func (o *Observer) observeAllIdle(ctx context.Context, now time.Time, f idleFacts, warnings *[]string) (start, due time.Time) {
	a := o.idle
	if a == nil || a.settings == nil {
		return time.Time{}, time.Time{}
	}
	verdict := o.idleVerdict(ctx, now, f, warnings)
	hold := ""
	if verdict == idleAll {
		start := a.start
		if a.start.IsZero() {
			start = now
		}
		reason, ok := o.holdReason(now, start, warnings)
		switch {
		case !ok:
			verdict = idleUnknown
		case reason != "":
			verdict, hold = idleHeld, reason
		}
	}
	if !f.openOK || f.openTasks == 0 {
		// With an open task the row of watch_wait.go owns the held line.
		a.recordHold(hold, warnings)
	}
	switch verdict {
	case idleBusy:
		a.ticks = 0
		a.start = time.Time{}
		a.clearNudged(warnings)
		return time.Time{}, time.Time{}
	case idleUnknown:
		// Neither ends nor starts the period; only busy or held does.
		return time.Time{}, time.Time{}
	case idleHeld:
		a.ticks = 0
		if a.start.IsZero() {
			a.start = now
		}
		return time.Time{}, time.Time{}
	}
	a.ticks++
	if a.start.IsZero() {
		a.start = now
	}
	nudged, _, err := a.settings.Setting(managerNudgedIdleKey)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager nudged-idle: %v", err))
		return time.Time{}, time.Time{}
	}
	if nudged != "" {
		return time.Time{}, time.Time{}
	}
	if a.ticks < 2 {
		return a.start, time.Time{}
	}
	return a.start, a.start
}

// clearNudged empties manager.nudged-idle when it holds a value. A failure is a
// warning; the period then stays marked until the next busy tick.
func (a *allIdle) clearNudged(warnings *[]string) {
	nudged, _, err := a.settings.Setting(managerNudgedIdleKey)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager nudged-idle: %v", err))
		return
	}
	if nudged == "" {
		return
	}
	if err := a.settings.SetSetting(managerNudgedIdleKey, ""); err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager nudged-idle: %v", err))
	}
}

// idleVerdict combines the parts. One busy part is enough for busy, even when
// another part could not be read; otherwise one unreadable part makes it unknown.
func (o *Observer) idleVerdict(ctx context.Context, now time.Time, f idleFacts, warnings *[]string) idleVerdict {
	parts := []idleVerdict{o.tasksVerdict(f), runsVerdict(f.runs), o.managerVerdict(now, warnings), o.architectVerdict(ctx, now, warnings)}
	verdict := idleAll
	for _, p := range parts {
		switch p {
		case idleBusy:
			return idleBusy
		case idleUnknown:
			verdict = idleUnknown
		}
	}
	return verdict
}

// tasksVerdict is idleBusy while a task is open and unknown when the count is.
func (o *Observer) tasksVerdict(f idleFacts) idleVerdict {
	switch {
	case !f.openOK:
		return idleUnknown
	case f.openTasks > 0:
		return idleBusy
	}
	return idleAll
}

// runsVerdict is idleAll when every live run's pane is idle or done.
func runsVerdict(runs []watchdog.Run) idleVerdict {
	verdict := idleAll
	for _, r := range runs {
		switch {
		case r.SourceError || r.Status == "unknown":
			verdict = idleUnknown
		case !herdr.WaitsForInput(r.Status):
			return idleBusy
		}
	}
	return verdict
}

// managerVerdict judges the manager pane from this tick's observeManager read.
func (o *Observer) managerVerdict(now time.Time, warnings *[]string) idleVerdict {
	if o.manager == nil || !o.managerRead.ok {
		return idleUnknown
	}
	return o.seatVerdict(o.idle.managerSeat, o.managerRead.status, now, warnings)
}

// architectVerdict reads the effective architect pane status: this
// repository's own architect.pane first, else the pane the shared home
// resolver names. Only when neither names a pane is the row exempt; a read
// error, a resolver error or a missing pane is unknown.
func (o *Observer) architectVerdict(ctx context.Context, now time.Time, warnings *[]string) idleVerdict {
	a := o.idle
	pane, _, err := a.settings.Setting(a.architectKey)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("architect pane: %v", err))
		return idleUnknown
	}
	if pane == "" && a.architectHome != nil {
		pane, err = a.architectHome(ctx)
		if err != nil {
			*warnings = append(*warnings, fmt.Sprintf("architect pane shared home: %v", err))
			return idleUnknown
		}
	}
	if pane == "" {
		return idleAll
	}
	if o.panes == nil {
		return idleUnknown
	}
	ps, err := o.panes.State(ctx, pane)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("architect pane %s: %v", pane, err))
		return idleUnknown
	}
	if !ps.Exists {
		return idleUnknown
	}
	return o.seatVerdict(a.architectSeat, ps.Status, now, warnings)
}

// seatVerdict is busy when the pane does not wait for input or when the seat
// waits for a background job (the rule of package seatbg, the board's too).
func (o *Observer) seatVerdict(seat, status string, now time.Time, warnings *[]string) idleVerdict {
	if !herdr.WaitsForInput(status) {
		if status == "" || status == "unknown" {
			return idleUnknown
		}
		return idleBusy
	}
	if seat == "" {
		return idleAll
	}
	background, _, err := o.idle.settings.Setting(seatbg.Key(seat))
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("seat %s background: %v", seat, err))
		return idleUnknown
	}
	if seatbg.Waiting(status, background, now) {
		return idleBusy
	}
	return idleAll
}
