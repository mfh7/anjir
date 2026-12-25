package watchdog

import (
	"fmt"
	"strings"
)

// IdleNudgeText is the nudge the all-idle row types into the manager pane. It
// says that new code work starts with a ticket, so an idle state never reads as
// leave to do the work by hand (GitHub issue #2).
const IdleNudgeText = "nobody is working and no ticket is open; new code work starts with anjir2 run; " + idleNudgeTail

// An open decision holds the all-idle nudge, not the notice after a finished or
// stopped task, which comes once per task. A line in the pane alone is a new
// turn, after which the next idle period nudges again (GitHub issue #52).
const waitForUser = "if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting"

// idleNudgeTail is the rest of the all-idle nudge, shared by every text that
// can take its place while a task waits ready to apply or held for continue.
const idleNudgeTail = "check whether an architect answer has not reached you (read the architect pane with herdr pane read, or ask with anjir2 say --to architect), then continue; " + waitForUser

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
		Text:       idleText(in.Stopped, in.Ready, in.Held, in.BlockedGoal),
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

// readyPart names the tasks that wait ready to apply, "" when none does. The
// sentence ends with "; " so a nudge can carry on with its tail.
func readyPart(ready []string) string {
	if len(ready) == 0 {
		return ""
	}
	return "ready to apply on a clean main checkout: " + strings.Join(ready, ", ") + "; "
}

// heldPart names the tasks that wait as held for continue, "" when none does.
// The sentence ends with "; " so a nudge can carry on with its tail.
func heldPart(held []string) string {
	if len(held) == 0 {
		return ""
	}
	return "held, waiting for continue: " + strings.Join(held, ", ") + "; "
}

// idleText is IdleNudgeText, or the same nudge with no ticket running while a
// task waits ready to apply or held for continue, plus the tasks that are still
// stopped and the blocked goal clause when there is one.
func idleText(stopped []StoppedTask, ready, held []string, blockedGoal string) string {
	text := IdleNudgeText
	if len(ready) > 0 || len(held) > 0 {
		text = "nobody is working and no ticket is running; " + readyPart(ready) + heldPart(held) + idleNudgeTail
	}
	if len(stopped) > 0 {
		text += "; still stopped: " + stoppedList(stopped)
	}
	return text + blockedGoalClause(blockedGoal)
}

// blockedGoalClause is the question clause the idle nudges append for a
// blocked goal, empty when there is none.
func blockedGoalClause(goal string) string {
	if goal == "" {
		return ""
	}
	return "; goal " + goal + " is blocked: ask the user one question about it with anjir2 decision add --open"
}

// finishedState is the state part of the row (f) text: the other open tickets
// or the absence of a running one, the tasks that wait ready to apply or held
// for continue, and every other task still stopped.
func finishedState(in Input, others []StoppedTask) string {
	var state string
	switch {
	case in.OpenTasks > 0:
		state = fmt.Sprintf("%d other ticket(s) open; ", in.OpenTasks) + readyPart(in.Ready) + heldPart(in.Held)
	case len(in.Ready) > 0 || len(in.Held) > 0:
		state = "no ticket is running; " + readyPart(in.Ready) + heldPart(in.Held)
	case len(others) > 0:
		state = "no ticket is running; "
	default:
		state = "no ticket is open; "
	}
	if len(others) > 0 {
		state += "still stopped: " + stoppedList(others) + "; "
	}
	return state
}

// finishedText is the row (f) text; a stopped task is named as a stop with its
// reason, and every other task still stopped is named after it. The tasks that
// wait ready to apply or held for continue are named too.
func finishedText(in Input) string {
	wait := waitForUser
	if in.OpenTasks == 0 {
		wait += blockedGoalClause(in.BlockedGoal)
	}
	wait += ")"
	var others []StoppedTask
	for _, s := range in.Stopped {
		if s.ID != in.NewestFinished {
			others = append(others, s)
		}
	}
	state := finishedState(in, others)
	if in.NewestStatus != "stopped" {
		return "what next? (" + in.NewestFinished + " finished; " + state + wait
	}
	why := ""
	if in.NewestReason != "" {
		why = ": " + in.NewestReason
	}
	return "what next? (" + in.NewestFinished + " stopped" + why + "; " + state + "close, continue or relaunch it; " + wait
}
