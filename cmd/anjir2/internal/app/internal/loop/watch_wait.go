package loop

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/seatbg"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// The row for an idle manager with no recorded reason (D-180, D-196). While a
// task is open, a manager that is idle on two ticks in a row is nudged once per
// idle period unless a reason holds: an open decision, a focused pane (at most
// focusHoldLimit), a background job it waits for, or a wait it recorded with
// `anjir2 wait` during its latest turn. A launched ticket alone is no reason.

// managerWait is the observer's memory of the manager's idle periods.
type managerWait struct {
	// idle is set when the last tick that read the pane saw the manager idle.
	idle bool
	// lastIdle is the time of the last tick that saw it idle; the next idle to
	// working change stores it as the start of the turn.
	lastIdle  time.Time
	idleTicks int
	start     time.Time
}

// taskLookup is the ledger read that tells whether a recorded wait still names
// an open task. The ledger satisfies it.
type taskLookup interface {
	Task(id string) (ledger.Task, error)
}

// observeWait updates the idle-period memory for this tick and returns the
// period start when the one nudge is due, zero otherwise. It also keeps the
// manager line of the board (watchdogstate.ManagerWaitKey) and the held line.
func (o *Observer) observeWait(now time.Time, f idleFacts, warnings *[]string) time.Time {
	a := o.idle
	if a == nil || a.settings == nil || o.manager == nil || a.managerSeat == "" {
		return time.Time{}
	}
	w := &a.wait
	if !o.managerRead.ok {
		w.idleTicks = 0
		return time.Time{}
	}
	status := o.managerRead.status
	switch {
	case herdr.WaitsForInput(status):
		if !w.idle {
			w.start, w.idleTicks = now, 0
		}
		w.idle, w.lastIdle = true, now
		w.idleTicks++
	case status == "working":
		if w.idle {
			a.storeTurnStart(w.lastIdle, warnings)
		}
		w.idle, w.idleTicks, w.start = false, 0, time.Time{}
		a.blocked = ""
	default:
		w.idleTicks = 0
	}
	if !f.openOK || f.openTasks == 0 && f.activeTasks <= 0 {
		// Without an open and without an active task the all-idle row owns
		// the held line. A ready-only ticket keeps a blocked manager's line
		// (STOPWAKE); unknown (-1) restores the pre-stage-2 path exactly.
		if f.openOK {
			a.recordManagerWait("", warnings)
		}
		return time.Time{}
	}
	if !w.idle || w.idleTicks == 0 {
		a.recordHold("", warnings)
		a.recordManagerWait("", warnings)
		return time.Time{}
	}
	line, ok := o.idleReason(now, warnings)
	if !ok {
		return time.Time{}
	}
	if line == "" {
		a.recordHold("", warnings)
		a.recordManagerWait(board.NoReasonLine, warnings)
		if w.idleTicks >= 2 && !o.unreasonedNudged(warnings) {
			return w.start
		}
		return time.Time{}
	}
	return time.Time{}
}

// unreasonedNudged tells whether this idle period already got its nudge: the
// executor stores the period start once the send went through. A failed read
// counts as nudged, so a ledger fault never causes a second nudge.
func (o *Observer) unreasonedNudged(warnings *[]string) bool {
	got, _, err := o.idle.settings.Setting(managerNudgedUnreasonedKey)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager nudged-unreasoned: %v", err))
		return true
	}
	return got == o.idle.wait.start.UTC().Format(time.RFC3339)
}

// idleReason names the reason that holds the nudge and records it for the
// board: the held line for a decision or a focused pane, the manager line for a
// background job or a recorded wait. line is empty when no reason holds; ok is
// false when a read failed, which holds the nudge and records nothing.
func (o *Observer) idleReason(now time.Time, warnings *[]string) (line string, ok bool) {
	a := o.idle
	if a.blocked != "" {
		// A TERHALANG block readable in this tick's tail: the official report
		// is the reason, held exactly like a background job or a recorded
		// wait. recordManagerWait stays the single writer of the board line.
		a.recordHold("", warnings)
		a.recordManagerWait(a.blocked, warnings)
		return a.blocked, true
	}
	hold, ok := o.holdReason(now, o.idle.wait.start, warnings)
	if !ok {
		return "", false
	}
	if hold != "" {
		a.recordHold(hold, warnings)
		a.recordManagerWait("", warnings)
		return hold, true
	}
	bg, ok := a.background(o.managerRead.status, now, warnings)
	if !ok {
		return "", false
	}
	if bg != "" {
		a.recordHold("", warnings)
		a.recordManagerWait(board.BackgroundWaitLine(bg), warnings)
		return bg, true
	}
	wait, ok := a.recordedWait(warnings)
	if !ok {
		return "", false
	}
	if wait != "" {
		a.recordHold("", warnings)
		a.recordManagerWait(wait, warnings)
		return wait, true
	}
	return "", true
}

// background is what the manager waits for as a background job, "" when none.
// A job with no recorded name still counts and reads "a job".
func (a *allIdle) background(status string, now time.Time, warnings *[]string) (string, bool) {
	value, _, err := a.settings.Setting(seatbg.Key(a.managerSeat))
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("seat %s background: %v", a.managerSeat, err))
		return "", false
	}
	if !seatbg.Waiting(status, value, now) {
		return "", true
	}
	what, _, err := a.settings.Setting(seatbg.WhatKey(a.managerSeat))
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("seat %s background-what: %v", a.managerSeat, err))
		return "", false
	}
	if what == "" {
		what = "a job"
	}
	return what, true
}

// recordedWait returns the manager line for the wait the manager recorded, ""
// when there is none that counts. It counts while its task is open or ready to
// apply and its time is at or after the start of the manager's latest turn.
func (a *allIdle) recordedWait(warnings *[]string) (string, bool) {
	value, _, err := a.settings.Setting(board.WaitKey(a.managerSeat))
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager wait: %v", err))
		return "", false
	}
	task, at, text, parsed := board.ParseWait(value)
	if !parsed {
		return "", true
	}
	turn, _, err := a.settings.Setting(board.TurnStartKey(a.managerSeat))
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager turn-start: %v", err))
		return "", false
	}
	if sec, perr := strconv.ParseInt(turn, 10, 64); perr == nil && at.Before(time.Unix(sec, 0)) {
		return "", true
	}
	src, has := a.settings.(taskLookup)
	if !has {
		return "", true
	}
	t, err := src.Task(task)
	if err != nil {
		// An unknown task cannot be waited for; any other failure is unknown.
		if !errors.Is(err, ledger.ErrTaskNotFound) {
			*warnings = append(*warnings, fmt.Sprintf("manager wait task %s: %v", task, err))
			return "", false
		}
		return "", true
	}
	if !board.OpenTaskStatus(t.Status) && t.Status != "ready" {
		return "", true
	}
	return board.WaitLine(task, at, text), true
}

// storeTurnStart records the start of the manager's latest turn.
func (a *allIdle) storeTurnStart(at time.Time, warnings *[]string) {
	if err := a.settings.SetSetting(board.TurnStartKey(a.managerSeat), strconv.FormatInt(at.Unix(), 10)); err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager turn-start: %v", err))
	}
}

// recordManagerWait stores the manager line, writing only when it changes.
func (a *allIdle) recordManagerWait(line string, warnings *[]string) {
	cur, _, err := a.settings.Setting(watchdogstate.ManagerWaitKey)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager-wait: %v", err))
		return
	}
	if cur == line {
		return
	}
	if err := a.settings.SetSetting(watchdogstate.ManagerWaitKey, line); err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager-wait: %v", err))
	}
}
