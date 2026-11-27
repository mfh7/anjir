package seat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// The wake of a manager wait-until mark (PROMISEWAKE B).

// wakeStepRunes bounds the step text in the wake line, so a long step never
// makes a typed line herdr cannot pass.
const wakeStepRunes = 300

// WokenKey is the setting that holds the wait-until value the manager was last
// woken for.
func WokenKey(seat string) string { return "seat." + seat + ".woken-until" }

// WakeText is the line typed into the manager pane when its wait-until time
// has come; the step is cut to wakeStepRunes runes.
func WakeText(until time.Time, text string) string {
	return "anjir2: it is past " + until.Local().Format("15:04") + ", the time you set with anjir2 wait --until: " + truncateRunes(text, wakeStepRunes) + "; do it now, or set a new wait."
}

// ObserveWake sends the wake line of each manager seat whose wait-until time
// has come: at the first tick at or after it while the manager pane waits for
// input, once per mark value (seat.<manager>.woken-until, kept across
// restarts). It never fails the tick: a failed read or typing is a warning, and
// the next tick tries again. A Seats without its pane readers, typing path or
// settings does nothing.
func (o *Seats) ObserveWake(ctx context.Context, now time.Time, warnings *[]string) {
	if o == nil || o.jobPanes == nil || o.seatPanes == nil || o.settings == nil {
		return
	}
	for _, s := range o.seats {
		if s.Manager {
			o.wakeSeat(ctx, s, now, warnings)
		}
	}
}

// wakeSeat sends the wake line for one seat when its mark is due and not yet
// woken and its pane exists and waits for input. The line goes through
// jobPanes.Prompt; in production that is herdr.Owned, whose nil means typed,
// sent to the session natively, or stored in the seat's pane queue, which the
// watchdog drains (ObserveQueue): a busy input line, a held seat or a Pi seat
// queues it. The woken value is stored only after that nil.
func (o *Seats) wakeSeat(ctx context.Context, s Seat, now time.Time, warnings *[]string) {
	value, _, err := o.settings.Setting(board.WaitUntilKey(s.Name))
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s wait-until: %v", s.Name, err))
		return
	}
	until, text, ok := board.ParseWaitUntil(value)
	if !ok || strings.TrimSpace(text) == "" || now.Before(until) {
		return
	}
	woken, _, err := o.settings.Setting(WokenKey(s.Name))
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s woken-until: %v", s.Name, err))
		return
	}
	if woken == value {
		return
	}
	pane, ok, err := o.settings.Setting(s.PaneKey)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s wake: %v", s.Name, err))
		return
	}
	if !ok || pane == "" {
		return
	}
	ps, err := o.seatPanes.PaneSession(ctx, pane)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s pane %s: %v", s.Name, pane, err))
		return
	}
	if !ps.Exists || !herdr.WaitsForInput(ps.Status) {
		return
	}
	if err := o.jobPanes.Prompt(ctx, pane, WakeText(until, text)); err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s pane %s wake: %v", s.Name, pane, err))
		return
	}
	if err := o.settings.SetSetting(WokenKey(s.Name), value); err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s woken-until: %v", s.Name, err))
	}
}
