package watchdog

import "time"

// evaluateManager evaluates the manager idle row (f).
// Unknown ManagerIdleSince (zero value) yields no action. The row nudges once
// per idle episode; after that it waits another full stall bound and then
// escalates once, so a manager that is still idle is not nudged every tick.
// The idle time runs from managerIdleStart, so a gap between two runs of one
// flow is not counted as idle.
func evaluateManager(in Input) Action {
	if in.DecisionOpen {
		return Action{Kind: "none"}
	}
	effectiveStall := stallAfter(in.StallAfter)

	// Unknown idle start time (zero value) - no action
	if in.ManagerIdleSince.IsZero() {
		return Action{Kind: "none"}
	}

	idleDuration := in.Now.Sub(managerIdleStart(in))

	if idleDuration < effectiveStall {
		return Action{Kind: "none"}
	}

	if in.ManagerNudges == 0 {
		return Action{
			Kind:   "nudge",
			Text:   "what next?",
			Reason: "manager idle with open tasks",
		}
	}

	// The episode already spent its one nudge. Escalate only after another
	// full stall bound, and the executor's escalate dedupe keeps it to one.
	if idleDuration < 2*effectiveStall {
		return Action{Kind: "none"}
	}

	return Action{
		Kind:   "escalate",
		Text:   "what next?",
		Reason: "manager idle with open tasks after a nudge",
	}
}

// managerIdleStart is the instant row (f) with open tasks measures idleness
// from: the later of ManagerIdleSince and LastRunLive. A zero LastRunLive is
// unknown, so ManagerIdleSince alone counts.
func managerIdleStart(in Input) time.Time {
	if in.LastRunLive.After(in.ManagerIdleSince) {
		return in.LastRunLive
	}
	return in.ManagerIdleSince
}

// managerFinishedWait is how long an idle manager with no open task waits before
// row (f) nudges it after a finished task (D-14). It is a constant, not a
// setting. A manager whose screen shows background work waits the full stall
// bound instead.
const managerFinishedWait = 60 * time.Second

// evaluateFinishedManager evaluates row (f) with no open task (D-10). It nudges
// the idle manager once per finished task: NewestFinished must be set and differ
// from NudgedAfter, and the idle episode must have lasted managerFinishedWait,
// or the full stall bound when ManagerBackground is set (D-14). The idle-episode
// count (ManagerNudges) does not gate it. It never escalates. Only a wait-until
// mark holds it, an open decision does not (D-2174).
func evaluateFinishedManager(in Input) Action {
	if in.WaitMarked {
		return Action{Kind: "none"}
	}
	if in.NewestFinished == "" || in.NewestFinished == in.NudgedAfter {
		return Action{Kind: "none"}
	}

	// Unknown idle start time (zero value) - no action
	if in.ManagerIdleSince.IsZero() {
		return Action{Kind: "none"}
	}

	wait := managerFinishedWait
	if in.ManagerBackground {
		wait = stallAfter(in.StallAfter)
	}
	if in.Now.Sub(in.ManagerIdleSince) < wait {
		return Action{Kind: "none"}
	}

	return Action{
		Kind:       "nudge",
		Text:       finishedText(in),
		Reason:     "manager idle with no open task after " + in.NewestFinished,
		FinishedID: in.NewestFinished,
	}
}
