package board

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// Stop is what the board knows about a task that waits for the user: a stopped
// task, or a task the flow stopped on an API error.
type Stop struct {
	// Why says why the task waits. The first source that has a line wins: the
	// api-block line, the newest real stop line, the newest real escalate line,
	// the last run's reason. Empty when the ledger has none of them.
	Why string
	// From names the source of Why: "api-block", "stop", "escalate" or "run".
	// Empty when Why is empty.
	From string
	// At is the time of the event Why came from; zero for a run reason.
	At time.Time
	// Cause is the task's last cause event, "" when it has none.
	Cause string
	// WorktreeKept is true when the newest real escalate line says the worktree
	// was kept.
	WorktreeKept bool
	// Tip and TipStage are the sha and the stage of the newest checkpoint event
	// that parses; empty when the task has none.
	Tip, TipStage string
}

// Line forms the stop data reads. The board imports neither the flow nor the
// app, so the prefixes are copied here; each one names its writer.
const (
	// stopPrefix starts the stop event cmd/anjir2/internal/app/stop_task.go
	// writes for `anjir2 stop` (stop_task.go:121-127).
	stopPrefix = "stop: "
	// stopOutsidePrefix starts the stop event for `anjir2 stop --outside`; the
	// flow reads the same text (flow/cause.go:29, StopOutsidePrefix).
	stopOutsidePrefix = "stop (outside): "
	// stopSignalPrefix and stopRequestPrefix start the reason after those two:
	// the signalled stop line stop_task.go writes, "SIGTERM" on macOS and Linux
	// and "stop request" on Windows. A stop line that starts with neither them
	// nor stopGonePrefix, such as the "not sent to pid" line, is no stop of a
	// process.
	stopSignalPrefix  = "SIGTERM to client pid "
	stopRequestPrefix = "stop request to client pid "
	// stopGonePrefix opens the reason of the gone-client stop line that
	// stopGoneClient (stop_task.go:220) writes without a signal; stopGoneCut
	// closes the pid before the reason.
	stopGonePrefix = "client pid "
	stopGoneCut    = " is gone: "
	// dryRunMarker marks the watchdog row of a dry run; no such row is real
	// (ledger.StripMarkers removes the marker too).
	dryRunMarker = " [dry-run]"
	// worktreeKeptCut starts the worktree note an escalate line appends
	// (flow/review_lanes.go:147).
	worktreeKeptCut = "; worktree kept"
	// worktreeKeptText is the note itself.
	worktreeKeptText = "worktree kept"
	// triedCut opens the lane list a lane exhaustion appends
	// (flow/review_lanes.go:147, flow/review_idle.go:41).
	triedCut = " (tried: "
)

// stopOf builds the stop data of a task. Only a task that waits for the user
// gets one: a stopped task, or a task the flow stopped on an API error. Every
// other status gives the zero Stop.
func stopOf(status string, runs []ledger.Run, events []ledger.Event) Stop {
	switch status {
	case "stopped":
	case "open", "working", "review":
		if l, ok := apiBlockLine(events); ok {
			return Stop{Why: l.Text, From: kindAPIBlock, At: apiBlockTime(events)}
		}
		return Stop{}
	default:
		return Stop{}
	}

	st := Stop{Cause: stopCause(events)}
	if esc, ok := newestEscalate(events); ok {
		st.WorktreeKept = strings.Contains(esc.Line, worktreeKeptText)
	}
	if cp, ok := newestCheckpoint(events); ok {
		st.Tip, st.TipStage = cp.SHA, cp.Stage
	}

	if e, ok := stopEvent(events); ok {
		if why, ok := stopReason(e.Line); ok {
			st.Why, st.From, st.At = why, "stop", parseTime(e.Time)
			return st
		}
	}
	if esc, ok := newestEscalate(events); ok {
		st.Why, st.From, st.At = escalateWhy(esc.Line), "escalate", parseTime(esc.Time)
		return st
	}
	if why, ok := runReason(runs); ok {
		st.Why, st.From = why, "run"
		return st
	}
	return st
}

// stopEvent is the newest stop event that no dispatch event follows: the stop
// request still stands, because the flow did not start the task again.
func stopEvent(events []ledger.Event) (ledger.Event, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		switch events[i].Kind {
		case "dispatch":
			return ledger.Event{}, false
		case "stop":
			return events[i], true
		}
	}
	return ledger.Event{}, false
}

// stopReason is the reason after the app's "stop: " or "stop (outside): "
// prefix, in either of its two forms: "SIGTERM to client pid <digits>: " or
// "stop request to client pid <digits>: " for a signalled stop, and "client
// pid <digits> is gone: " for the gone-client stop recorded without a signal.
// ok is false for every other stop line, the "not sent to pid" line among
// them.
func stopReason(line string) (string, bool) {
	rest, ok := strings.CutPrefix(line, stopOutsidePrefix)
	if !ok {
		rest, ok = strings.CutPrefix(line, stopPrefix)
	}
	if !ok {
		return "", false
	}
	if tail, ok := strings.CutPrefix(rest, stopSignalPrefix); ok {
		return digitsReason(tail, ": ")
	}
	if tail, ok := strings.CutPrefix(rest, stopRequestPrefix); ok {
		return digitsReason(tail, ": ")
	}
	if tail, ok := strings.CutPrefix(rest, stopGonePrefix); ok {
		return digitsReason(tail, stopGoneCut)
	}
	return "", false
}

// digitsReason returns the text after "<digits><cut>" in s, and false when s
// does not open with ASCII digits before that cut.
func digitsReason(s, cut string) (string, bool) {
	pid, reason, ok := strings.Cut(s, cut)
	if !ok || !digits(pid) {
		return "", false
	}
	return reason, true
}

// digits reports whether s is one or more ASCII digits.
func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// newestEscalate is the newest escalate event of a task that is not a dry run.
func newestEscalate(events []ledger.Event) (ledger.Event, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == "escalate" && !strings.Contains(events[i].Line, dryRunMarker) {
			return events[i], true
		}
	}
	return ledger.Event{}, false
}

// escalateWhy is an escalate line as the stop data shows it: markers stripped,
// the worktree note and the lane list cut off.
func escalateWhy(line string) string {
	why := ledger.StripMarkers(line)
	if i := strings.Index(why, worktreeKeptCut); i >= 0 {
		why = why[:i]
	}
	if i := strings.LastIndex(why, triedCut); i >= 0 && strings.HasSuffix(why, ")") {
		why = why[:i]
	}
	return why
}

// runReason is the reason of the last run that has one, as waitLine reads it.
func runReason(runs []ledger.Run) (string, bool) {
	for i := len(runs) - 1; i >= 0; i-- {
		if runs[i].Reason.Valid && runs[i].Reason.String != "" {
			return runs[i].Reason.String, true
		}
	}
	return "", false
}

// checkpoint is the part of a checkpoint event the stop data keeps
// (flow/checkpoint.go:16-24).
type checkpoint struct {
	Stage string `json:"stage"`
	SHA   string `json:"sha"`
}

// newestCheckpoint is the newest checkpoint event whose line parses; a line
// that does not parse is passed over.
func newestCheckpoint(events []ledger.Event) (checkpoint, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind != "checkpoint" {
			continue
		}
		var cp checkpoint
		if err := json.Unmarshal([]byte(events[i].Line), &cp); err != nil {
			continue
		}
		return cp, true
	}
	return checkpoint{}, false
}

// apiBlockTime is the time of the newest api-block event: the event apiBlockLine
// takes its line from.
func apiBlockTime(events []ledger.Event) time.Time {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == kindAPIBlock {
			return parseTime(events[i].Time)
		}
	}
	return time.Time{}
}
