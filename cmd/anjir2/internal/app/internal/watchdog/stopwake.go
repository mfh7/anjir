package watchdog

import (
	"strconv"
	"time"
)

// ManagerWakeText is the fixed line the watchdog types into a manager pane
// that idles with an active ticket and no TERHALANG report (GitHub #61 stage
// 2, STOPWAKE). It is ONE line of 263 runes: the ledger row stores it through
// withMarkers, which cuts the line to 200 runes minus the markers, while the
// typed prompt is always the whole text (the executor's row contract,
// landed with the loop wiring).
const ManagerWakeText = "anjir2: a ticket is still active and you idle with no TERHALANG report: do the next step now, or stop in the blocked format: TERHALANG: <one sentence: the cause> BUTUH: <one sentence: the decision or access needed> SUDAH DICOBA: <what was tried, with each result>"

// stopWakeReason is the reason of a wake action row.
const stopWakeReason = "manager idle with active tickets, no TERHALANG report"

// stopWakeEscalatePrefix opens the reason of the exhausted-wakes escalate.
// The reason carries the episode period in RFC3339, so the executor's
// same-reason scan can date the escalate even when its mark store failed.
const stopWakeEscalatePrefix = "manager idle with active tickets after "

// evaluateStopWake is the pure STOPWAKE rule. It wakes an idle manager with an
// active ticket (ActiveTasks: open+working+review+ready) that filed no
// TERHALANG report, past the per-repo threshold ManagerWakeAfter, up to
// ManagerWakeRetries attempts per episode, and offers the exhausted escalate
// once the attempts are spent. Zero-safe: with ManagerWakeAfter unset
// the row is off, so every pre-existing input keeps its exact behaviour.
//
// The idle time runs from managerIdleStart, the same clock row (f) uses: a gap
// between two runs of one flow is not idle time. ManagerWakePeriod must equal
// that start, else the facts come from another episode and nothing fires.
// A known wake-related row time (ManagerLastWake) paces the next wake whether
// the row was accepted or failed: a failed Prompt spends no attempt yet holds
// the retry a full ManagerWakeAfter, so a wake row never comes more than once
// per threshold and the row-(f) escalate episodes they reopen stay paced.
// Only a first attempt with no row at all fires unpaced.
//
// Once the attempts are spent the escalate is offered on every tick; the
// executor (landed with the loop wiring) writes it at most once per episode,
// gated by its mark and by its same-reason row.
func evaluateStopWake(in Input) Action {
	if in.ManagerWakeAfter <= 0 || !in.ManagerIdle || in.ActiveTasks <= 0 {
		return Action{Kind: "none"}
	}
	// Holds: a readable TERHALANG block, a provider-blocked manager seat
	// (seat.<manager seat>.api-error, the #60 seat data), an open decision or
	// a wait mark (DecisionOpen folds the wait marks) — none of these is an
	// idle manager without a cause.
	if in.ManagerBlocked || in.ManagerAPIError || in.DecisionOpen {
		return Action{Kind: "none"}
	}
	if in.ManagerIdleSince.IsZero() {
		return Action{Kind: "none"}
	}
	start := managerIdleStart(in)
	if !in.ManagerWakePeriod.Equal(start) {
		return Action{Kind: "none"}
	}
	if in.Now.Sub(start) < in.ManagerWakeAfter {
		return Action{Kind: "none"}
	}
	if in.ManagerWakes < in.ManagerWakeRetries {
		// A known row time paces, accepted or failed, even before the first
		// attempt was spent; only a first attempt with no row fires unpaced,
		// and counted attempts with an unknown row time fail closed.
		if !in.ManagerLastWake.IsZero() {
			if in.Now.Sub(in.ManagerLastWake) < in.ManagerWakeAfter {
				return Action{Kind: "none"}
			}
		} else if in.ManagerWakes > 0 {
			return Action{Kind: "none"}
		}
		return Action{
			Kind:       "wake",
			Text:       ManagerWakeText,
			Reason:     stopWakeReason,
			WakePeriod: start,
		}
	}
	return Action{
		Kind:       "stopwake-escalate",
		Reason:     stopWakeEscalatePrefix + strconv.Itoa(in.ManagerWakeRetries) + " wakes (since " + start.Format(time.RFC3339) + ")",
		WakePeriod: start,
	}
}
