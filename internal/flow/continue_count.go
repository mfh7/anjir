package flow

import (
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// uncountedContinues counts the continues that started no agent: a
// "continue:" dispatch followed, before the next one, by a stop that says no
// reviewer lane started, with no flow run started while that round ran. A hand
// run is the user's own work, never the continue's.
func uncountedContinues(events []ledger.Event, runs []ledger.Run) int {
	n := 0
	for i, event := range events {
		if !isContinueDispatch(event) {
			continue
		}
		stop, ok := firstEscalate(events[i+1:])
		if !ok || !strings.HasPrefix(stop.Line, noLaneStartedPrefix) {
			continue
		}
		from, err := time.Parse(time.RFC3339, event.Time)
		if err != nil {
			continue
		}
		to, err := time.Parse(time.RFC3339, stop.Time)
		if err != nil {
			continue
		}
		if !flowRunStarted(runs, from, to.Add(time.Second)) {
			n++
		}
	}
	return n
}

// isContinueDispatch reports whether an event is one of the continues
// continueCount counts.
func isContinueDispatch(event ledger.Event) bool {
	return event.Kind == "dispatch" && strings.HasPrefix(event.Line, "continue:")
}

// firstEscalate returns the first escalate event before the next continue
// dispatch: the stop the round that followed the dispatch ended with.
func firstEscalate(events []ledger.Event) (ledger.Event, bool) {
	for _, event := range events {
		if isContinueDispatch(event) {
			return ledger.Event{}, false
		}
		if event.Kind == "escalate" {
			return event, true
		}
	}
	return ledger.Event{}, false
}

// flowRunStarted reports whether a flow run started in the window. The window
// ends one second after the escalate, because an event time is whole seconds
// and a run time has a fraction.
func flowRunStarted(runs []ledger.Run, from, to time.Time) bool {
	for _, run := range runs {
		if run.Origin == ledger.OriginHand {
			continue
		}
		at, err := time.Parse(time.RFC3339, run.StartedAt)
		if err != nil {
			continue
		}
		if !at.Before(from) && at.Before(to) {
			return true
		}
	}
	return false
}
