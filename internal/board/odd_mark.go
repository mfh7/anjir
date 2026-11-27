package board

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// OddMark is the odd behaviour the loop watchdog last saw in a task's run pane:
// the mark the flow's guard reads on its next tick (D-563, DEGEN1). It is a
// sighting, not a decision: the guard interrupts the agent once and stops the
// task on a second stretch of the same wait.
type OddMark struct {
	// Pane is the run pane the mark names, e.g. "w8:p1D3".
	Pane string
	// Kind is the mark's kind: O1 degenerate output, O2 cycling screen or O3
	// frozen behind a timer.
	Kind string
	// What is the text the mark carries for its kind.
	What string
	// At is the time of the mark row; zero when the task has none.
	At time.Time
	// Interrupted is true when the flow's guard wrote its interrupt note for
	// this kind after the mark.
	Interrupted bool
}

// Line forms an odd mark reads. The board imports neither the loop nor the
// flow, so the prefix is copied here; each constant names its writer.
const (
	// oddOutputPrefix starts the mark loop/watch_odd.go:57 writes:
	// "odd-output <pane> <kind>: <what>".
	oddOutputPrefix = "odd-output "
	// runMarkerOpen opens the run marker withMarkers appends, " [run:<id>]"
	// (loop/watch_escalate.go:162).
	runMarkerOpen = " [run:"
	// guardOddNote is the note flow/guard_odd.go:91 writes after it interrupts
	// the agent; the kind in it is the mark's kind.
	guardOddNote = "odd output (%s): interrupted the agent and asked it to continue"
)

// oddKind reports whether kind is one the loop writes: O1, O2 or O3
// (loop/watch_odd.go:25-35). A mark with any other kind is no mark.
func oddKind(kind string) bool {
	switch kind {
	case "O1", "O2", "O3":
		return true
	}
	return false
}

// oddMarkOf builds the odd mark of a task: the newest real odd-output row of its
// running run. Only an active task has a run pane the watchdog watches, so every
// other status gives the zero OddMark.
func oddMarkOf(status string, runs []ledger.Run, events []ledger.Event) OddMark {
	switch status {
	case "open", "working", "review":
	default:
		return OddMark{}
	}
	runID, ok := runningRunID(runs)
	if !ok {
		return OddMark{}
	}
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		if e.Kind != "watchdog" || strings.Contains(e.Line, dryRunMarker) {
			continue
		}
		if id, ok := runMarkerID(e.Line); !ok || id != runID {
			continue
		}
		m, ok := oddMarkLine(ledger.StripMarkers(e.Line))
		if !ok {
			continue
		}
		m.At = parseTime(e.Time)
		m.Interrupted = interruptedAfter(events[i+1:], m.Kind)
		return m
	}
	return OddMark{}
}

// runningRunID is the id of the task's running run; the last one when the
// ledger has several, as runText shows it.
func runningRunID(runs []ledger.Run) (int64, bool) {
	var id int64
	ok := false
	for _, r := range runs {
		if r.Status == "running" {
			id, ok = r.ID, true
		}
	}
	return id, ok
}

// runMarkerID is the id in the run marker the line carries, " [run:<id>]".
func runMarkerID(line string) (int64, bool) {
	i := strings.LastIndex(line, runMarkerOpen)
	if i < 0 {
		return 0, false
	}
	rest := line[i+len(runMarkerOpen):]
	end := strings.IndexByte(rest, ']')
	if end < 0 || !digits(rest[:end]) {
		return 0, false
	}
	id, err := strconv.ParseInt(rest[:end], 10, 64)
	return id, err == nil
}

// oddMarkLine reads a mark line with its markers stripped,
// "odd-output <pane> <kind>: <what>". ok is false for every other line: another
// watchdog row, a line without a pane, a kind the loop does not write.
func oddMarkLine(line string) (OddMark, bool) {
	rest, ok := strings.CutPrefix(line, oddOutputPrefix)
	if !ok {
		return OddMark{}, false
	}
	pane, rest, ok := strings.Cut(rest, " ")
	if !ok || pane == "" {
		return OddMark{}, false
	}
	kind, what, ok := strings.Cut(rest, ": ")
	if !ok || !oddKind(kind) {
		return OddMark{}, false
	}
	return OddMark{Pane: pane, Kind: kind, What: what}, true
}

// interruptedAfter reports whether the flow's guard wrote its interrupt note
// for kind in the rows after the mark. The note carries no marker, so the row
// is compared as filed.
func interruptedAfter(events []ledger.Event, kind string) bool {
	note := fmt.Sprintf(guardOddNote, kind)
	for _, e := range events {
		if e.Kind == "watchdog" && e.Line == note {
			return true
		}
	}
	return false
}
