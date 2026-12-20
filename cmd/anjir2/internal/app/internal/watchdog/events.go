package watchdog

import (
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// Event line prefixes the executor writes to the ledger's watchdog events and
// the observer counts back. Each action line starts with the prefix, followed
// by the pane id it acted on, so a restarted observer rebuilds the counts from
// the ledger instead of starting at zero.
const (
	// EventRelaunch marks a relaunch of the agent in a pane.
	EventRelaunch = "relaunch"
	// EventNudge marks a nudge sent to the agent in a pane.
	EventNudge = "nudge"
	// EventResume marks a resume sent to the agent in a pane.
	EventResume = "resume"
	// EventSwitchModel marks a model switch for the agent in a pane.
	EventSwitchModel = "switch-model"
	// EventManagerNudge marks a nudge sent to the manager pane.
	EventManagerNudge = "manager-nudge"
	// EventManagerWake marks a STOPWAKE wake line sent to the manager pane
	// (GitHub #61 stage 2). It is NOT a manager-nudge: countManagerNudges keeps
	// counting only the manager-nudge prefix, so row (f)'s nudge-count math is
	// untouched by wake rows.
	EventManagerWake = "manager-wake"
	// EventOdd marks an odd behaviour the observer found in a run pane
	// (DEGEN1); the flow guard reads it, the watchdog does not count it.
	EventOdd = "odd-output"
)

// DecisionPrefixes are the line prefixes of a watchdog or decider decision: a
// row that changed something on the user's behalf and that the end summary
// must list so the user can revert it.
var DecisionPrefixes = []string{
	"decide ",
	"answer ",
	"nudge ",
	"resume ",
	"relaunch ",
	"switch-model ",
	"checkpoint ",
	"manager-nudge ",
}

// IsDecisionLine reports whether a stored watchdog line is a decision, with its
// internal markers stripped.
func IsDecisionLine(line string) bool {
	line = StripMarkers(line)
	for _, prefix := range DecisionPrefixes {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

// DecisionLines returns the decision lines of a task's events in time order,
// one per row: every watchdog row whose line is a decision and every escalate
// row. The internal markers ([fp:...], [dry-run], [run:...]) are stripped, so
// the lines are printable as they are. A row whose line carries no decision is
// not returned.
func DecisionLines(events []ledger.Event) []string {
	var out []string
	for _, e := range events {
		if e.Kind != "watchdog" && e.Kind != "escalate" {
			continue
		}
		line := StripMarkers(e.Line)
		if e.Kind == "escalate" || IsDecisionLine(line) {
			out = append(out, e.Time+" "+line)
		}
	}
	return out
}
