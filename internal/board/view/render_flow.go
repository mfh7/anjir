package view

import (
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// titleRow is a task's first row: "<id>  <title>  <tier>  <elapsed>". The
// title takes the room left and is cut with "…" only when it does not fit.
// Narrow frames drop the tier and the elapsed time.
func titleRow(it board.Item, width int, narrow bool, now time.Time) row {
	id := sanitize(it.ID)
	var tail []part
	if !narrow {
		if tier := sanitize(it.Tier); tier != "" {
			tail = append(tail, part{"  " + tier, ""})
		}
		if el := elapsed(it, now); el != "" {
			tail = append(tail, part{"  " + el, dim})
		}
	}
	tailLen := 0
	for _, p := range tail {
		tailLen += runeLen(p.text)
	}
	parts := []part{{id, bold}}
	if room := width - runeLen(id) - 2 - tailLen; room > 0 {
		parts = append(parts, part{"  " + cutEll(sanitize(it.Title), room), ""})
	}
	return row{parts: append(parts, tail...)}
}

// stageRow is a task's stages, indented under its title row: "<name> <symbol>"
// per stage, joined by two spaces, with the note in parentheses after the
// symbol. The row is built from whole stages: stages are added from the left
// while they fit in width, and at the first one that does not, the row ends
// with "…" right after the last stage shown. A row that fits entirely is
// unchanged. Its row is the first to go in a compact frame, oldest task first.
func stageRow(it board.Item, width int) row {
	const indent = "    "
	parts := []part{{indent, ""}}
	left := width - runeLen(indent)
	for i, st := range it.Stages {
		text := stageText(st)
		need := runeLen(text)
		if i > 0 {
			need += 2
		}
		// The last stage needs no room for the ellipsis; any other stage
		// leaves one cell, so that "…" can follow it when the next one does
		// not fit.
		reserve := 1
		if i == len(it.Stages)-1 {
			reserve = 0
		}
		if need+reserve > left {
			parts = append(parts, part{"…", dim})
			return row{parts: parts, drop: dropStageRow, id: it.ID}
		}
		if i > 0 {
			parts = append(parts, part{"  ", ""})
		}
		parts = append(parts, part{text, stageSGR(st.State)})
		left -= need
	}
	return row{parts: parts, drop: dropStageRow, id: it.ID}
}

// stageText is one stage: "<name> <symbol>", and the note in parentheses.
func stageText(st board.Stage) string {
	text := sanitize(st.Name) + " " + stageSymbol(st.State)
	if note := sanitize(st.Note); note != "" {
		text += " (" + note + ")"
	}
	return text
}

// stageSymbol is the one-cell symbol of a stage state.
func stageSymbol(st board.StageState) string {
	switch st {
	case board.StateDone:
		return "✓"
	case board.StateActive:
		return "▸"
	case board.StateFailed:
		return "✗"
	}
	return "·"
}

// stageSGR is the color of a stage state: done green, active bold yellow,
// failed bold red, waiting dim.
func stageSGR(st board.StageState) string {
	switch st {
	case board.StateDone:
		return green
	case board.StateActive:
		return "\x1b[1;33m"
	case board.StateFailed:
		return "\x1b[1;31m"
	}
	return dim
}

// reasonRow is what a NEEDS YOU task waits for, of the task id: its event kind
// and text.
func reasonRow(id string, l board.Line) row {
	return row{
		parts: []part{{"    ", ""}, {l.Kind + " ", kindSGR[l.Kind]}, {l.Text, ""}},
		drop:  dropReasonRow,
		id:    id,
	}
}

// waitRow is a row of a group that belongs to no task, such as a seat that waits
// for the user: drawn like a reason row, but never dropped from the compact view.
func waitRow(l board.Line) row {
	return row{parts: []part{{"    ", ""}, {l.Kind + " ", kindSGR[l.Kind]}, {sanitize(l.Text), ""}}}
}

// resultText is the result a finished task shows: its latest line, except that
// a merge line "landed <...>" shows only "landed", since the line repeats the
// task's id and title.
func resultText(l board.Line) string {
	if l.Kind == "merge" && strings.HasPrefix(l.Text, "landed ") {
		return "landed"
	}
	return l.Text
}

// finishedRow is a DONE or CLOSED task: "<mark> <id>  <title>  <elapsed>
// <result>". The result is the latest event line, cut to the room left. The
// title may use three fifths of the room the result does not need.
func finishedRow(it board.Item, mark, sgr string, width int, now time.Time) row {
	id := sanitize(it.ID)
	head := []part{{mark, sgr}, {" " + id, bold}, {"  ", ""}}
	headLen := runeLen(mark) + 1 + runeLen(id) + 2
	elText := ""
	if el := elapsed(it, now); el != "" {
		elText = "  " + el
	}
	avail := width - headLen - runeLen(elText)
	title, result := sanitize(it.Title), sanitize(resultText(it.Line))
	titleRoom := avail
	if result != "" {
		share := min(runeLen(result), max(avail, 0)*2/5)
		titleRoom = avail - 2 - share
	}
	t := cutEll(title, titleRoom)
	parts := append(head, part{t, ""})
	if elText != "" {
		parts = append(parts, part{elText, dim})
	}
	if left := avail - runeLen(t) - 2; result != "" && left >= 1 {
		parts = append(parts, part{"  " + cutEll(result, left), ""})
	}
	return row{parts: parts}
}

// doneSummary is the one DONE row of a compact frame: the count, then the
// newest finished task and its result. The newest is the latest finished.
func doneSummary(items []board.Item, width int) row {
	newest := items[0]
	for _, it := range items[1:] {
		if it.Finished.Compare(newest.Finished) >= 0 {
			newest = it
		}
	}
	parts := []part{
		{fmt.Sprintf("done: %d", len(items)), groupSGR[board.GroupDone]},
		{"  " + sanitize(newest.ID), bold},
	}
	if result := sanitize(resultText(newest.Line)); result != "" {
		parts = append(parts, part{"  " + result, ""})
	}
	return row{parts: cutParts(parts, width), drop: dropDoneRow}
}
