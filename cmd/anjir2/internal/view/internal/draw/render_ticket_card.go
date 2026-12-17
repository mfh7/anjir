package draw

import (
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The narrow ticket card: the head row with the task's state and total, the
// title row and the word track of its stages, as the approved Narrow and
// BusyNarrow frames draw them (D-628). The card names every stage in words, not
// the box's single letters. The detail rows under the track are in
// render_ticket_card_detail.go (BL3b).

// cardIDCells is the width of the card's id column: the longest id, or "task",
// and the two blanks that keep the phrase off it. It is the rule ticketLayout
// uses for the box's id column.
func cardIDCells(tasks []board.Item) int {
	id := Cells("task")
	for _, it := range tasks {
		id = max(id, Cells(sanitize(it.ID)))
	}
	return id + 2
}

// cardPhrase is the head row's state word: the first rule of the phrase table
// that holds. A time is left out when the stage's start is unknown.
func cardPhrase(it board.Item, now time.Time) string {
	switch {
	case it.Status == "ready":
		return "ready"
	case landActive(it):
		st, _ := ticketStage(it, "land")
		return cardStageTime("applying", st.Start, now)
	case landFailed(it):
		return "apply failed"
	case waitsForYou(it):
		if st, ok := failedStage(it); ok {
			switch {
			case stoppedOnNoLane(it):
				return st.Name + ": no lane"
			case !st.End.IsZero():
				return st.Name + " failed"
			default:
				return st.Name + " stopped"
			}
		}
		if it.Line.Kind == "api-block" {
			return "api-block"
		}
		return "stopped"
	}
	for _, st := range cardStages(it) {
		if st.State == board.StateActive {
			return cardStageTime(st.Name, st.Start, now)
		}
	}
	for _, st := range cardStages(it) {
		if st.State == board.StateWaiting {
			return "waits for " + st.Name
		}
	}
	return ""
}

// cardStageTime is "<word> <time>" from a stage's start to now, or the word
// alone when the start is unknown, as cellTime leaves the time out.
func cardStageTime(word string, start, now time.Time) string {
	if start.IsZero() {
		return word
	}
	return word + " " + ticketDur(now.Sub(start))
}

// cardStages are the stages a card reads, in flow order: the brief round when
// the task had one, then the stages of board.Item.Stages.
func cardStages(it board.Item) []board.Stage {
	var stages []board.Stage
	if it.Brief.Name != "" {
		stages = append(stages, it.Brief)
	}
	return append(stages, it.Stages...)
}

// cardTrack is the word track of a task: the brief round when it ran, then
// every stage in order, joined by " › ". A reused or skipped brief round has no
// word, and a spec task draws its stage span as one dim part, as the wide box
// does.
func cardTrack(it board.Item) []part {
	if it.Tier == "spec" && len(it.Stages) > 0 {
		return []part{{specSpan(it), dim}}
	}
	var stages []board.Stage
	if it.Brief.Name != "" && it.Brief.Note != board.NoteReused && it.Brief.Note != "skipped" {
		stages = append(stages, it.Brief)
	}
	stages = append(stages, it.Stages...)
	var parts []part
	for i, st := range stages {
		if i > 0 {
			parts = append(parts, part{" › ", dim})
		}
		parts = append(parts, cardStageWord(st)...)
	}
	return parts
}

// cardStageWord is one stage of the track: its name and glyph in the style of
// its state. A done stage keeps its word plain and colours only the ✓; every
// other state colours the word with the glyph.
func cardStageWord(st board.Stage) []part {
	land := st.Name == "land"
	switch st.State {
	case board.StateDone:
		if st.Name == "review" && st.Note == "blocking" {
			return []part{{st.Name + " ✗", ticketRed}}
		}
		return []part{{st.Name, ""}, {" ✓", green}}
	case board.StateActive:
		if land {
			return []part{{"apply ↻", ticketCyan}}
		}
		return []part{{st.Name + " ▸", ticketCyan}}
	case board.StateFailed:
		if land {
			return []part{{"apply ✗", ticketRed}}
		}
		if st.End.IsZero() {
			return []part{{st.Name + " ■", ticketRed}}
		}
		return []part{{st.Name + " ✗", ticketRed}}
	case board.StateWaiting:
		if land && st.Note == board.NoteHeld {
			return []part{{"held ◆", ticketYellow}}
		}
		if land && st.Note == board.NoteReady {
			return []part{{"ready ◆", ticketYellow}}
		}
		return []part{{st.Name + " ·", dim}}
	}
	return nil
}

// ticketCard is one task's card in a box inner+4 cells wide. The head row is
// the task's own row, the one the view selects; no row of the card drops as a
// detail row, because a ticket row is never given up (n-fit).
func ticketCard(it board.Item, idCells, inner int, now time.Time) []row {
	rows := []row{
		cardHeadRow(it, idCells, inner, now),
		cardTitleRow(it, inner),
	}
	if track := cardTrack(it); len(track) > 0 {
		rows = append(rows, cardTrackRow(it, track, inner))
	}
	return rows
}

// cardHeadRow is the card's first row: the glyph and id in the row's colour, the
// state phrase, and the total right aligned at the inner end. A phrase that
// does not fit is cut with "…", and one blank stays before the total.
func cardHeadRow(it board.Item, idCells, inner int, now time.Time) row {
	glyph, sgr := rowGlyph(it)
	total := totalCell(it, now)
	avail := inner - 2 - idCells - Cells(total)
	if total != "" {
		avail--
	}
	phrase := cutCellsEll(cardPhrase(it, now), max(avail, 0))
	content := []part{
		{glyph + " ", sgr},
		{padCells(sanitize(it.ID), idCells), sgr},
	}
	if phrase != "" {
		content = append(content, part{phrase, sgr})
	}
	if pad := inner - 2 - idCells - Cells(phrase) - Cells(total); pad > 0 {
		content = append(content, part{strings.Repeat(" ", pad), ""})
	}
	if total != "" {
		content = append(content, part{total, dim})
	}
	return row{parts: boxRow(content, inner+4, dim).parts, id: it.ID, title: true}
}

// cardTitleRow is the card's title row: two blanks and the task's title, cut to
// the inner width. It carries no colour.
func cardTitleRow(it board.Item, inner int) row {
	content := []part{
		{"  ", ""},
		{cutCellsEll(sanitize(it.Title), max(inner-2, 0)), ""},
	}
	return row{parts: boxRow(content, inner+4, dim).parts, id: it.ID}
}

// cardTrackRow is the card's word track under two blanks.
func cardTrackRow(it board.Item, track []part, inner int) row {
	content := append([]part{{"  ", ""}}, track...)
	return row{parts: boxRow(content, inner+4, dim).parts, id: it.ID}
}
