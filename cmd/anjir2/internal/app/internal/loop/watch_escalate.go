package loop

import (
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// escalatedBefore reports whether this escalate is a duplicate: the same line
// already appears after the last non-escalate row of the same run. Every other
// row of the run starts a new episode, so a stall that comes back after
// progress escalates again, while progress of ANOTHER run leaves this episode
// alone. A row without a run marker (a report, a manager row, a legacy row) can
// belong to any run, so it ends every episode: the dedupe fails closed and
// notifies again rather than stay silent. When the read fails it falls back to
// the last escalate row, so a transient read error does not repeat one.
//
// The comparison is escalationKey: one episode gives one row per run and per
// mode, so dry-run mode dedupes exactly like mode on, while switching the mode
// escalates the same stall again in the new one.
func (e *Executor) escalatedBefore(task string, runID int64, line string) bool {
	events, err := e.Recorder.Events(task)
	if err != nil {
		return e.lastEscalateMatches(task, line)
	}
	return duplicateEscalate(events, runID, line)
}

// lastEscalateMatches is the fail-closed fallback of escalatedBefore: it
// compares against the last escalate row of the task.
func (e *Executor) lastEscalateMatches(task, line string) bool {
	last, ok, err := e.Recorder.LastEvent(task, "escalate")
	if err != nil || !ok {
		return false
	}
	return escalationKeyOf(last) == escalationKeyOf(line)
}

// duplicateEscalate reports whether an escalate row with the same escalation
// key as wantLine already appears after the last non-escalate row that ends this
// episode (see rowEndsEpisode). events is the task's whole history in ledger order. The
// key keeps the run marker and the mode, so two runs that reuse a pane and a
// reason never dedupe against each other, and neither do two modes; a row
// without a marker belongs to run 0 and only matches another row without one.
// An odd mark is passed over like an escalate row: a sighting is not progress,
// so it never ends the episode and never repeats the escalate and its manager
// notify.
//
// The provider-error escalate (GitHub #60) is strictly once per block: it is
// deduped by endsEpisode instead of rowEndsEpisode, so an UNMARKED row - the
// gap line a restarted watchdog writes for every running task
// (watch_loop_run.go:writeGapRows), or any other unmarked task event - does NOT
// end its episode and does NOT re-escalate and re-notify it. Only a row that
// carries the run's own marker ends a provider episode, so a run that resumes
// (a checkpoint "progressed" row, a resume, a nudge) can be escalated again on
// a later provider error.
func duplicateEscalate(events []ledger.Event, runID int64, wantLine string) bool {
	want := escalationKeyOf(wantLine)
	provider := isProviderEscalate(wantLine)
	start := -1 // index of the last non-escalate row that ends this run episode
	for i, ev := range events {
		if isEscalateRow(ev) || isOddMarkRow(ev) || !endsEpisode(ev.Line, runID, provider) {
			continue
		}
		start = i
	}
	for i, ev := range events {
		if i <= start || !isEscalateRow(ev) {
			continue
		}
		if escalationKeyOf(ev.Line) == want {
			return true
		}
	}
	return false
}

// providerEscalateReason opens the reason of the once-only provider-error
// escalate (GitHub #60); see watchdog.evaluateRun and seat apiError labels.
const providerEscalateReason = "provider error: "

// isProviderEscalate reports whether an escalate line is the once-only provider
// error escalate. Its reason is the text after the "<task> <pane>: " prefix,
// with the markers stripped first; the task and pane hold no ": " of their own
// (a pane's separator colon has no space), so the first ": " is the delimiter.
func isProviderEscalate(line string) bool {
	reason := watchdog.StripMarkers(line)
	if i := strings.Index(reason, ": "); i >= 0 {
		reason = reason[i+len(": "):]
	}
	return strings.HasPrefix(reason, providerEscalateReason)
}

// endsEpisode is the episode boundary of duplicateEscalate. A provider escalate
// is ended only by a row that carries its own run's marker (real progress of
// that run), never by an unmarked row such as the gap row (GitHub #60). Every
// other escalate keeps rowEndsEpisode unchanged.
func endsEpisode(line string, runID int64, provider bool) bool {
	if provider {
		return rowInRun(line, runID)
	}
	return rowEndsEpisode(line, runID)
}

// escalationReasonRunes bounds the reason part of an escalate key. It sits
// below the room every stored row keeps for its own reason, so the stored row
// and the line the executor is about to write describe the same episode even
// when the reason is long. Only the reason is bounded: the run identity and the
// mode are separate parts of the key and are never cut.
const escalationReasonRunes = 120

// escalationKey is the identity of an escalate row for the dedupe: its reason
// text, the watchdog mode that wrote it, and the run marker the row carries.
// The parts are kept apart, so a long reason can never truncate the run marker
// away (two runs that reuse a pane and a reason still differ), and a dry-run
// row never quiets a live one (a mode switch escalates the same stall again in
// the new mode). A row without a run marker belongs to run 0.
type escalationKey struct {
	reason string
	dryRun bool
	run    string
}

// escalationKeyOf reads the key of a stored row or of the line about to be
// written. Both forms carry the same reason text and the same markers, so the
// comparison is exact: the reason is cut to escalationReasonRunes and the
// markers, which sit at the end of the line, are read whole.
func escalationKeyOf(line string) escalationKey {
	return escalationKey{
		reason: truncateRunes(watchdog.StripMarkers(line), escalationReasonRunes),
		dryRun: strings.HasSuffix(line, watchdog.DryRunMarker),
		run:    runMarkerOf(line),
	}
}

// runMarkerOf returns the run marker a stored row carries (" [run:<id>]"), or
// "" when it carries none. withMarkers appends the marker after the reason, so
// the last marker-looking text is the row's own.
func runMarkerOf(line string) string {
	i := strings.LastIndex(line, watchdog.RunMarkerPrefix)
	if i < 0 {
		return ""
	}
	end := strings.IndexByte(line[i:], ']')
	if end < 0 {
		return ""
	}
	return line[i : i+end+1]
}

// rowEndsEpisode reports whether a non-escalate row ends the episode of the
// run. Run 0 means the manager row and the user-question rows: they belong to
// the task, not to a run, so EVERY non-escalate row of the task ends their
// episode, whatever run marker it carries. For a real run the episode is per
// run: a row that carries this run's marker, or a row that carries no marker at
// all, ends it, while a row of another run is progress of that run only.
func rowEndsEpisode(line string, runID int64) bool {
	if runID == 0 {
		return true
	}
	if !strings.Contains(line, watchdog.RunMarkerPrefix) {
		return true
	}
	return rowInRun(line, runID)
}

// rowInRun reports whether a stored row belongs to the run. A row without a
// run marker belongs to run 0 only.
func rowInRun(line string, runID int64) bool {
	marker := watchdog.RunMarker(runID)
	if marker == "" {
		return !strings.Contains(line, watchdog.RunMarkerPrefix)
	}
	return strings.Contains(line, marker)
}

// isEscalateRow reports whether a stored row is an escalate row.
func isEscalateRow(ev ledger.Event) bool { return ev.Kind == "escalate" }

// isOddMarkRow reports whether a stored row is an odd mark (DEGEN1b1): a
// watchdog row whose stripped line starts with the odd-output prefix. Such a
// row is a sighting, not progress, so the escalate dedupe passes over it.
func isOddMarkRow(ev ledger.Event) bool {
	if ev.Kind != "watchdog" {
		return false
	}
	_, ok := eventPane(watchdog.StripMarkers(ev.Line), watchdog.EventOdd)
	return ok
}

// withMarkers appends the run marker and, in dry-run mode, the dry-run marker,
// keeping the whole line inside the 200-rune budget the watchdog keeps for a
// row (the ledger keeps more). The markers must
// survive the ledger's truncation: a stored row that lost its run marker would
// dedupe across runs, and a dry-run row that lost its marker could not be told
// apart from a delivered one. A row of run 0 keeps no run marker; a dry-run
// marker is still added for it.
func withMarkers(line string, runID int64, dryRun bool) string {
	suffix := watchdog.RunMarker(runID)
	if dryRun {
		suffix += watchdog.DryRunMarker
	}
	room := 200 - len([]rune(suffix))
	if room < 0 {
		room = 0
	}
	return truncateRunes(line, room) + suffix
}

// escalateFrom builds the escalate action of the same run and pane for a
// reason found while executing an action. It keeps the run id, so the escalate
// row is scoped to the run that produced it.
func escalateFrom(action watchdog.Action, reason string) watchdog.Action {
	return watchdog.Action{
		Kind:   "escalate",
		Task:   action.Task,
		Pane:   action.Pane,
		RunID:  action.RunID,
		Reason: reason,
	}
}
