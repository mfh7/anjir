package draw

import (
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The tickets box of a wide frame. The functions here are pure and no caller
// reaches them until BL2b4 wires the box into RenderView; the detail rows under
// each task are in render_ticket_detail.go.

// ticketColumnMinima are the narrowest widths of the box's stage columns, in
// ticketStageNames order: brief, write, test, review, fix, verify, land. They
// are the approved frame's columns (Q8).
var ticketColumnMinima = [7]int{9, 9, 9, 10, 6, 7, 8}

const (
	// ticketTotalMin is the narrowest width of the total column: the frame's
	// six cells, which hold "30m13" and "1h05" with a blank to spare.
	ticketTotalMin = 6
	// ticketGlyphCells is the width of the two cells before the id column: the
	// row's glyph and one blank.
	ticketGlyphCells = 2
	// ticketLegend is the box's last row: every glyph the box draws, in words.
	ticketLegend = "✓ done  ▸ running  ■ stopped  ✗ failed  ◆ ready  ↻ applying  · next  – not needed  (time per stage)"
)

// ticketCols is the width of every column of the tickets box, in cells. The id
// column holds the id and the two blanks after it; the stage columns are in
// ticketStageNames order.
type ticketCols struct {
	id, title, total int
	stages           [7]int
}

// ticketLayout measures the box's columns over its tasks and says whether the
// box fits an inner width of inner cells at all. The id column holds the
// longest id, a stage column starts at the frame's minimum, and the columns
// then take the cells of their widest cell, in box order, while the title keeps
// one cell. ok is false when even the minima leave the title under minTitle, so
// a narrower pane keeps today's body (Q1 (e)).
//
// ok reads the inner width, the id column and the minima only, never now, so
// the body's row count cannot change with the clock (F3).
func ticketLayout(tasks []board.Item, inner int, now time.Time) (ticketCols, bool) {
	l := ticketCols{id: Cells("task"), total: ticketTotalMin}
	copy(l.stages[:], ticketColumnMinima[:])
	var need [7]int
	totalNeed := ticketTotalMin
	for _, it := range tasks {
		l.id = max(l.id, Cells(sanitize(it.ID)))
		for i, name := range ticketStageNames {
			need[i] = max(need[i], Cells(stageCell(it, name, now).text)+1)
		}
		totalNeed = max(totalNeed, Cells(totalCell(it, now))+1)
	}
	// The id column is the longest id, or "task", and the two blanks that keep
	// the title off it.
	l.id += 2
	minSum := ticketTotalMin
	for _, w := range l.stages {
		minSum += w
	}
	if inner-ticketGlyphCells-l.id-1-minSum < minTitle {
		return ticketCols{}, false
	}
	// The cells the columns may take while the title keeps one cell. Each
	// column takes its need, or what is left, and the spare shrinks by it.
	spare := inner - (ticketGlyphCells + l.id + 1 + 1 + minSum)
	for i := range l.stages {
		take := min(max(need[i]-l.stages[i], 0), spare)
		l.stages[i] += take
		spare -= take
	}
	take := min(max(totalNeed-l.total, 0), spare)
	l.total += take
	fixed := ticketGlyphCells + l.id + 1 + l.total
	for _, w := range l.stages {
		fixed += w
	}
	l.title = inner - fixed
	return l, true
}

// ticketHeader is the header row of a box width cells wide: the column names,
// dim, each starting where its column starts in a task row.
func ticketHeader(l ticketCols, width int) row {
	parts := []part{
		{strings.Repeat(" ", ticketGlyphCells) + padCells("task", l.id), dim},
		{padCells(cutCellsEll("title", l.title-1), l.title), dim},
		{" ", dim},
	}
	for i, name := range ticketStageNames {
		parts = append(parts, ticketCell(part{name, dim}, l.stages[i]))
	}
	parts = append(parts, ticketTotalCell(part{"total", dim}, l.total))
	return row{parts: boxRow(parts, width, dim).parts}
}

// ticketCell is one cell of a row in its column: the text cut to one cell less
// than the column, which keeps a blank between the columns, then padded to the
// whole column.
func ticketCell(p part, width int) part {
	return part{padCells(cutCellsEll(p.text, width-1), width), p.sgr}
}

// ticketTotalCell is the total column's cell: the text cut like any other cell
// and right aligned.
func ticketTotalCell(p part, width int) part {
	return part{padLeft(cutCellsEll(p.text, width-1), width), p.sgr}
}

// ticketTotalSGR is the total column's style: the row's colour without the bold
// that the glyph and the id keep.
func ticketTotalSGR(sgr string) string {
	return strings.Replace(sgr, "\x1b[1;", "\x1b[", 1)
}

// ticketRow is one task's row of a box width cells wide: its glyph and id in
// the row's colour, its title, one cell per stage and the total, right aligned.
// A spec task draws one span of its stages over the whole stage width, as the
// grid does. The row keeps the task's id and title flag, so the view can select
// it.
func ticketRow(it board.Item, l ticketCols, width int, now time.Time) row {
	glyph, sgr := rowGlyph(it)
	parts := []part{
		{glyph + " ", sgr},
		{padCells(sanitize(it.ID), l.id), sgr},
		{padCells(cutCellsEll(sanitize(it.Title), l.title), l.title), ""},
		{" ", ""},
	}
	if it.Tier == "spec" && len(it.Stages) > 0 {
		span := 0
		for _, w := range l.stages {
			span += w
		}
		parts = append(parts, part{padCells(cutCellsEll(specSpan(it), span), span), ""})
	} else {
		for i, name := range ticketStageNames {
			parts = append(parts, ticketCell(stageCell(it, name, now), l.stages[i]))
		}
	}
	parts = append(parts, ticketTotalCell(part{totalCell(it, now), ticketTotalSGR(sgr)}, l.total))
	return row{parts: boxRow(parts, width, dim).parts, id: it.ID, title: true}
}

// ticketsBox is the tickets box of a wide frame width cells wide: the title
// with the number of open tasks, the header, one row per task with its detail
// rows under it, then in the full layout a blank row and the legend. A compact
// frame draws no blank and no legend (Q9). The box spans the pane's width, so
// its rows reach the last column (BL2a G8).
func ticketsBox(s board.Snapshot, tasks []board.Item, width int, now time.Time, compact bool) []row {
	inner := max(width-4, 0)
	l, ok := ticketLayout(tasks, inner, now)
	if !ok {
		// A frame below the box boundary keeps today's body instead (Q1 (e)),
		// so no caller asks for a box that does not fit.
		return nil
	}
	title := []part{{"tickets", bold}, {fmt.Sprintf(" · %d open", len(tasks)), dim}}
	rows := []row{boxTop(title, width, dim), ticketHeader(l, width)}
	for _, it := range tasks {
		rows = append(rows, ticketRow(it, l, width, now))
		rows = append(rows, detailRows(s, it, ticketGlyphCells+l.id, inner)...)
	}
	if !compact {
		rows = append(rows, boxRow(nil, width, dim))
		rows = append(rows, boxRow([]part{{ticketLegend, dim}}, width, dim))
	}
	return append(rows, boxBottom(width, dim))
}
