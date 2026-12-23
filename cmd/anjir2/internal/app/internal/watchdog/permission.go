package watchdog

import "strings"

// permissionCountdown is the text Claude Code shows under a tool permission
// prompt while the harness will block the request by itself when the countdown
// ends.
const permissionCountdown = "automatically block this request in"

// permissionAction is row b for a tool permission prompt. The watchdog never
// answers it, not by a rule, a decider or a shortcut. While the countdown is on
// screen the harness blocks the request by itself, so the action is a no-op.
// Without a countdown the session waits for the user, so the row escalates once
// (the executor dedupes it per episode). The no-op is Kind "none", which
// Evaluate drops, so no ledger row is written for it.
func permissionAction(run Run) Action {
	if strings.Contains(run.Dialog.Text, permissionCountdown) {
		return Action{
			Kind:   "none",
			Reason: "permission prompt: the harness blocks it by itself",
		}
	}
	command, cut := commandLine(run.Dialog.Text), 120
	reason := "permission prompt waits for the user: "
	if run.Dialog.Command != "" {
		command, cut = run.Dialog.Command, 600
		reason += truncateRunes(command, cut) + "; anjir2 seat answer " + run.Task + " --allow-once or --deny, outside the list ask the user"
	} else {
		reason += truncateRunes(command, cut)
	}
	return Action{
		Kind:   "escalate",
		Task:   run.Task,
		Pane:   run.Pane,
		Reason: reason,
	}
}

// commandLine returns the line of a dialog text that names the command: the
// first line with a backquoted span, else the first non-empty line.
func commandLine(text string) string {
	var first string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.Count(line, "`") >= 2 {
			return line
		}
		if first == "" {
			first = line
		}
	}
	return first
}
