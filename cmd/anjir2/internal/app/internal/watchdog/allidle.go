package watchdog

import (
	"fmt"
	"strings"
)

// IdleNudgeText is the nudge the all-idle row types into the manager pane.
const IdleNudgeText = "nobody is working and no ticket is open; check whether an architect answer has not reached you (read the architect pane with herdr pane read, or ask with anjir2 say --to architect), then continue; if you wait for the user, say so in one line and keep waiting"

// evaluateNoTicketManager is row (f) with no open task. The old per-finished-task
// nudge goes first. When it fires in a period that is due, it carries the period,
// so the executor marks the period and the all-idle row does not fire again in
// it. Otherwise the all-idle row decides; it never escalates.
func evaluateNoTicketManager(in Input) Action {
	if len(in.Runs) == 0 {
		if action := evaluateFinishedManager(in); action.Kind != "none" {
			// Marks the period from its first tick, so the all-idle row does
			// not type a second nudge on the next one.
			action.IdlePeriod = in.IdleStart
			return action
		}
	}
	return evaluateAllIdle(in)
}

// evaluateAllIdle nudges the manager once per all-idle period (D-165). The
// observer already decided that everything is idle and that the state held for
// two ticks, so the row only needs the period it is due for.
func evaluateAllIdle(in Input) Action {
	if in.IdlePeriod.IsZero() {
		return Action{Kind: "none"}
	}
	action := Action{
		Kind:       "nudge",
		Text:       idleText(in.Stopped),
		Reason:     "everything is idle with no open task",
		IdlePeriod: in.IdlePeriod,
	}
	// This one nudge also settles the newest finished task, so the old row does
	// not type a second nudge into the same period.
	if in.NewestFinished != "" && in.NewestFinished != in.NudgedAfter {
		action.FinishedID = in.NewestFinished
	}
	return action
}

// StoppedTask is a task that is stopped now, with its cut stop reason.
type StoppedTask struct{ ID, Reason string }

// stoppedList renders the stopped tasks as "<id> (<reason>)", joined by commas.
func stoppedList(stopped []StoppedTask) string {
	parts := make([]string, len(stopped))
	for i, s := range stopped {
		parts[i] = s.ID
		if s.Reason != "" {
			parts[i] += " (" + s.Reason + ")"
		}
	}
	return strings.Join(parts, ", ")
}

// idleText is IdleNudgeText, plus the tasks that are still stopped.
func idleText(stopped []StoppedTask) string {
	if len(stopped) == 0 {
		return IdleNudgeText
	}
	return IdleNudgeText + "; still stopped: " + stoppedList(stopped)
}

// finishedText is the row (f) text; a stopped task is named as a stop with its
// reason, and every other task still stopped is named after it.
func finishedText(in Input) string {
	const wait = "if you wait for the user, say so in one line and keep waiting)"
	var others []StoppedTask
	for _, s := range in.Stopped {
		if s.ID != in.NewestFinished {
			others = append(others, s)
		}
	}
	state := "no ticket is open; "
	if in.OpenTasks > 0 {
		state = fmt.Sprintf("%d other ticket(s) open; ", in.OpenTasks)
		if len(others) > 0 {
			state = fmt.Sprintf("%d other ticket(s) open; still stopped: ", in.OpenTasks) + stoppedList(others) + "; "
		}
	} else if len(others) > 0 {
		state = "no ticket is running; still stopped: " + stoppedList(others) + "; "
	}
	if in.NewestStatus != "stopped" {
		return "what next? (" + in.NewestFinished + " finished; " + state + wait
	}
	why := ""
	if in.NewestReason != "" {
		why = ": " + in.NewestReason
	}
	return "what next? (" + in.NewestFinished + " stopped" + why + "; " + state + "close, continue or relaunch it; " + wait
}
