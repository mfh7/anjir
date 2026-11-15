package board

import "github.com/mfh7/anjir/v2/internal/ledger"

// causeUnset is the cause text a stop writes when the flow cannot name it.
const causeUnset = "unset"

// stopCause is the text of a task's last cause event, "" when it has none.
func stopCause(events []ledger.Event) string {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == "cause" {
			return events[i].Line
		}
	}
	return ""
}

// withCause puts the stop cause in front of a stopped task's line. A prefix,
// so a cut at the pane width never hides it.
func withCause(l Line, events []ledger.Event) Line {
	c := stopCause(events)
	if c == "" || c == causeUnset {
		l.Text = "[cause not set] " + l.Text
		return l
	}
	l.Text = "[cause: " + c + "] " + l.Text
	return l
}
