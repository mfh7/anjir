package draw

import (
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The tickets box gives every task one cell per stage, with the time the stage
// took. This file holds those cells, the row's glyph and the task's total:
// pure functions of a board item, a time and nothing else, so the box can be
// laid out and settled before the view knows where it scrolls. RenderView does
// not call them until the box is wired in (BL2b4).
//
// The forms are the approved frame's (D-628, Main and Busy, "Mockup rows" of the
// BL2b brief): a done stage shows "✓ <time>", a running one "▸ <time>", an
// unstarted one "·", a stage the task does not need "–", and the land column
// says "◆ ready", "↻ <time>" or "✗ apply" instead of a plain stage mark. A time
// is left out, never faked, when the ledger does not know both of its ends.

// The box's colours: a failed stage in bold red, a running or applying one in
// bold cyan, a ready land in bold yellow. They are the strip's own colours
// (stripDecide, stripRun, stripReady), written here because the box colours a
// cell and not a whole count.
const (
	ticketRed    = "\x1b[1;31m"
	ticketCyan   = "\x1b[1;36m"
	ticketYellow = "\x1b[1;33m"
)

// ticketStageNames are the box's stage columns, in flow order: the brief round
// first, then the stages of board.Item.Stages.
var ticketStageNames = []string{"brief", "write", "test", "review", "fix", "verify", "land"}

// ticketDur is a stage time or a task total in the box's form: "4m17" under an
// hour, "1h05" from an hour on. A negative time counts as zero, so a clock
// before a stage's start never draws a time from the future.
func ticketDur(d time.Duration) string {
	s := int(max(d, 0) / time.Second)
	if s < 3600 {
		return fmt.Sprintf("%dm%02d", s/60, s%60)
	}
	return fmt.Sprintf("%dh%02d", s/3600, s%3600/60)
}

// ticketStage is the stage one box column draws: the brief round for the
// "brief" column, else the stage of that name. ok is false when the task has
// no such stage, and the cell is "–".
func ticketStage(it board.Item, name string) (board.Stage, bool) {
	if name == "brief" {
		return it.Brief, it.Brief.Name != ""
	}
	for _, st := range it.Stages {
		if st.Name == name {
			return st, true
		}
	}
	return board.Stage{}, false
}

// cellTime is a cell's glyph and the time between two event times: "✓ 4m17".
// A time whose two ends are not both known is left out, so the cell is the
// glyph alone.
func cellTime(glyph string, from, to time.Time) string {
	if from.IsZero() || to.IsZero() {
		return glyph
	}
	return glyph + " " + ticketDur(to.Sub(from))
}

// stageCell is one stage cell of a task row.
func stageCell(it board.Item, name string, now time.Time) part {
	st, ok := ticketStage(it, name)
	if !ok {
		return part{"–", dim}
	}
	switch st.State {
	case board.StateWaiting:
		if name == "land" && st.Note == board.NoteHeld {
			return part{"◆ held", ticketYellow}
		}
		if name == "land" && st.Note == board.NoteReady {
			return part{"◆ ready", ticketYellow}
		}
		return part{"·", dim}
	case board.StateActive:
		glyph := "▸"
		if name == "land" {
			glyph = "↻"
		}
		return part{cellTime(glyph, st.Start, now), ticketCyan}
	case board.StateDone:
		switch {
		case name == "brief" && st.Note == board.NoteReused:
			return part{"✓ reused", green}
		case name == "brief" && st.Note == "skipped":
			return part{"✓ skipped", green}
		case name == "review" && st.Note == "blocking":
			return part{cellTime("✗", st.Start, st.End), ticketRed}
		}
		return part{cellTime("✓", st.Start, st.End), green}
	}
	// Failed. The land stage names the apply that stopped; a stage with an end
	// shows how long it ran; a stage a stop ended early shows the wait from its
	// start to the task's own stop. A stop with no reviewer lane left is a
	// named state, not a time.
	if name == "land" {
		return part{"✗ apply", ticketRed}
	}
	if !st.End.IsZero() {
		return part{cellTime("✗", st.Start, st.End), ticketRed}
	}
	if stoppedOnNoLane(it) {
		return part{"■ no lane", ticketRed}
	}
	return part{cellTime("■", st.Start, it.Finished), ticketRed}
}

// stoppedOnNoLane reports whether a task's stop line says the review round had
// no lane left: the flow's two no-lane texts, read after the cause prefix a
// stopped task's line carries.
func stoppedOnNoLane(it board.Item) bool {
	text := it.Line.Text
	if rest, ok := strings.CutPrefix(text, "[cause not set] "); ok {
		text = rest
	} else if strings.HasPrefix(text, "[cause: ") {
		if _, rest, ok := strings.Cut(text, "] "); ok {
			text = rest
		}
	}
	return strings.Contains(text, "no reviewer lane left") ||
		strings.HasPrefix(text, "no reviewer lane started: ")
}

// totalCell is the box's total column: the task's age, or for a finished task
// its whole duration. Empty when the ledger gives no creation time.
func totalCell(it board.Item, now time.Time) string {
	if it.Created.IsZero() {
		return ""
	}
	end := now
	if !it.Finished.IsZero() {
		end = it.Finished
	}
	return ticketDur(end.Sub(it.Created))
}

// rowGlyph is the glyph and the colour of a task's row in the box: the state of
// the whole task, so every row has one glyph that matches its cells. A stopped
// task shows the failure it stopped on, or a stop.
func rowGlyph(it board.Item) (glyph, sgr string) {
	switch {
	case it.Status == "stopped" || it.Line.Kind == "api-block":
		if hasFailedCell(it) {
			return "✗", ticketRed
		}
		return "■", ticketRed
	case it.Status == "ready":
		return "◆", ticketYellow
	case it.Status == "done":
		return "✓", green
	case landActive(it):
		return "↻", ticketCyan
	}
	return "▸", ticketCyan
}

// hasFailedCell reports whether one of a task's stage cells is a failure. No
// failed cell keeps a time from now, so the zero clock is enough to read them.
func hasFailedCell(it board.Item) bool {
	for _, name := range ticketStageNames {
		if strings.HasPrefix(stageCell(it, name, time.Time{}).text, "✗") {
			return true
		}
	}
	return false
}

// rowRank orders the rows of the box: a stop first, then a failure, a running
// task, an applying one, and the ready ones last (Q2). A finished task is
// drawn on an idle board only, which has no box; it ranks after every open one.
func rowRank(it board.Item) int {
	glyph, _ := rowGlyph(it)
	switch glyph {
	case "■":
		return 0
	case "✗":
		return 1
	case "▸":
		return 2
	case "↻":
		return 3
	case "◆":
		return 4
	}
	return 5
}
