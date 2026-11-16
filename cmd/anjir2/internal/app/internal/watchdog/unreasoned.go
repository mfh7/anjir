package watchdog

// UnreasonedNudgeText is the nudge for an idle manager with an open task and no
// recorded reason to wait (D-180, D-196).
const UnreasonedNudgeText = `you are idle with no recorded reason: do the work you announced (D-180), or record what you wait for with anjir2 wait T-n "<next step>"`

// evaluateOpenTaskManager is the manager's rows while a task is open. The row
// for an idle manager with no recorded reason goes first and fires even while a
// writer works. Row (f) stays the later escalation, and only when no run is
// live and the new row did not fire in the same tick.
func evaluateOpenTaskManager(in Input) []Action {
	if !in.ManagerIdle || in.OpenTasks == 0 {
		return nil
	}
	if !in.UnreasonedIdle.IsZero() {
		return []Action{{
			Kind:             "nudge",
			Text:             UnreasonedNudgeText,
			Reason:           "manager idle with an open task and no recorded reason",
			UnreasonedPeriod: in.UnreasonedIdle,
		}}
	}
	if len(in.Runs) > 0 {
		return nil
	}
	if action := evaluateManager(in); action.Kind != "none" {
		return []Action{action}
	}
	return nil
}
