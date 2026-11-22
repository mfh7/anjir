package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The box's own rows are the golden rows of render_ticket_cells_test.go less
// the detail rows, which BL2b3 draws: a detail row's content starts with the
// nine blanks of the glyph and id columns and then a label word.

// plainBox is a box's rows as the lines a frame draws them, styles left out.
func plainBox(rows []row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = plainText(r.parts)
	}
	return out
}

// withoutDetailRows drops the detail rows of a golden: the ones whose content
// starts with nine blanks and a label word.
func withoutDetailRows(rows []string) []string {
	var out []string
	for _, r := range rows {
		cells := []rune(r)
		content := string(cells[2 : len(cells)-2])
		detail := false
		for _, label := range []string{"now", "last", "lane", "land", "ready"} {
			if strings.HasPrefix(content, strings.Repeat(" ", 9)+label+" ") {
				detail = true
				break
			}
		}
		if !detail {
			out = append(out, r)
		}
	}
	return out
}

// ticketColumnStarts are the offsets of the box's columns in a row's content:
// the stage columns in ticketStageNames order, then the total. The glyph, its
// blank, the id column, the title and the blank after the title come first.
func ticketColumnStarts(l ticketCols) (stages [7]int, total int) {
	at := ticketGlyphCells + l.id + l.title + 1
	for i, w := range l.stages {
		stages[i] = at
		at += w
	}
	return stages, at
}

// boxCell is the text of a row's content at one column, without the column's
// padding.
func boxCell(t *testing.T, content string, at, width int) string {
	t.Helper()
	cells := []rune(content)
	if at+width > len(cells) {
		t.Fatalf("content %q has no cells %d..%d", content, at, at+width)
	}
	return strings.TrimSpace(string(cells[at : at+width]))
}

// hasPart reports whether parts holds a piece with this text and style.
func hasPart(parts []part, text, sgr string) bool {
	for _, p := range parts {
		if p.text == text && p.sgr == sgr {
			return true
		}
	}
	return false
}

// rowPart is the first piece of parts with this text.
func rowPart(t *testing.T, parts []part, text string) part {
	t.Helper()
	for _, p := range parts {
		if p.text == text {
			return p
		}
	}
	t.Fatalf("no piece %q in %q", text, parts)
	return part{}
}

// TestTicketsBoxMatchesMockup: at 110 columns the box is the Main and Busy
// frames' own rows, less their detail rows.
func TestTicketsBoxMatchesMockup(t *testing.T) {
	cases := []struct {
		name string
		snap board.Snapshot
		now  time.Time
		rows []string
	}{
		{"main", mainTicketsSnap(), wideNow(), mainTicketsGolden},
		{"busy", busyTicketsSnap(), busyNow(), busyTicketsGolden},
	}
	for _, c := range cases {
		got := plainBox(ticketsBox(c.snap, ticketsTasks(c.snap), 110, c.now, false))
		want := withoutDetailRows(c.rows)
		if !slices.Equal(got, want) {
			t.Errorf("%s: box rows differ\n got:\n%s\nwant:\n%s",
				c.name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// TestTicketsBoxColumnsWiden: a column takes the cells of its widest cell, the
// title gives them up, and every row keeps the box's width.
func TestTicketsBoxColumnsWiden(t *testing.T) {
	now := wideNow()
	base := now.Add(-time.Hour)
	it := board.Item{
		ID: "T-1000", Title: "a title that gives a column its cells", Tier: "reviewed", Status: "working",
		Created: base,
		Stages: []board.Stage{
			doneStage("write", base, 9*time.Minute),
			{Name: "fix", State: board.StateDone, Start: base, End: base.Add(4*time.Minute + 17*time.Second)},
			waitingStage("land"),
		},
	}
	tasks := []board.Item{it}
	const inner, width = 106, 110
	l, ok := ticketLayout(tasks, inner, now)
	if !ok {
		t.Fatalf("ticketLayout(%d) says the box does not fit", inner)
	}
	if l.id != 8 {
		t.Errorf("id column = %d, want 8 for the 6-cell id T-1000", l.id)
	}
	if l.stages[4] != 7 {
		t.Errorf("fix column = %d, want 7 for the cell %q", l.stages[4], stageCell(it, "fix", now).text)
	}
	want := inner - ticketGlyphCells - l.id - 1 - l.total
	for _, w := range l.stages {
		want -= w
	}
	if l.title != want {
		t.Errorf("title column = %d, want the %d cells the columns left", l.title, want)
	}
	for _, line := range plainBox(ticketsBox(board.Snapshot{}, tasks, width, now, false)) {
		if w := Cells(line); w != width {
			t.Errorf("row is %d cells, want %d: %q", w, width, line)
		}
	}
}

// TestTicketsBoxLayoutBoundary: the box fits exactly where the minima leave the
// title minTitle cells, and not one cell below, for a 3-cell and a 5-cell id.
func TestTicketsBoxLayoutBoundary(t *testing.T) {
	cases := []struct {
		name  string
		snap  board.Snapshot
		inner int
	}{
		{"3-cell ids", frameSnapshot(), 93},
		{"5-cell ids", mainTicketsSnap(), 94},
	}
	for _, c := range cases {
		tasks := ticketsTasks(c.snap)
		l, ok := ticketLayout(tasks, c.inner, frameNow())
		if !ok {
			t.Fatalf("%s: ticketLayout(%d) says the box does not fit", c.name, c.inner)
		}
		if l.title != minTitle {
			t.Errorf("%s: title column = %d at inner %d, want %d", c.name, l.title, c.inner, minTitle)
		}
		if _, ok := ticketLayout(tasks, c.inner-1, frameNow()); ok {
			t.Errorf("%s: ticketLayout(%d) says the box fits, want it to fail one cell below", c.name, c.inner-1)
		}
	}
}

// TestTicketsLayoutIgnoresNow: the clock moves a column's width but never
// whether the box fits, so the body's row count cannot change with it (F3).
func TestTicketsLayoutIgnoresNow(t *testing.T) {
	now := wideNow()
	it := board.Item{
		ID: "T-9", Title: "an active verify", Tier: "reviewed", Status: "working",
		Created: now.Add(-(time.Hour + 5*time.Minute)),
		Stages: []board.Stage{
			doneStage("write", now.Add(-30*time.Minute), time.Minute),
			{Name: "verify", State: board.StateActive, Start: now.Add(-(14*time.Minute + 6*time.Second))},
			waitingStage("land"),
		},
	}
	tasks := []board.Item{it}
	for _, inner := range []int{93, 94} {
		early, okEarly := ticketLayout(tasks, inner, time.Time{})
		late, okLate := ticketLayout(tasks, inner, now)
		if !okEarly || !okLate {
			t.Fatalf("inner %d: ticketLayout ok = %v at the zero clock, %v at now", inner, okEarly, okLate)
		}
		if early.title == late.title && early.stages == late.stages && early.total == late.total {
			t.Errorf("inner %d: the columns did not move with the clock", inner)
		}
		earlyRows := len(ticketsBox(board.Snapshot{}, tasks, inner+4, time.Time{}, false))
		lateRows := len(ticketsBox(board.Snapshot{}, tasks, inner+4, now, false))
		if earlyRows != lateRows {
			t.Errorf("inner %d: %d box rows at the zero clock, %d at now", inner, earlyRows, lateRows)
		}
	}
}

// TestTicketsBoxCutsByCells: titles of emoji and CJK text are cut by cells, so
// every cell stays in its column and every row keeps the box's width.
func TestTicketsBoxCutsByCells(t *testing.T) {
	s := wideTitleSnapshot()
	tasks := ticketsTasks(s)
	const inner, width = 106, 110
	l, ok := ticketLayout(tasks, inner, frameNow())
	if !ok {
		t.Fatalf("ticketLayout(%d) says the box does not fit", inner)
	}
	starts, totalAt := ticketColumnStarts(l)
	rows := plainBox(ticketsBox(s, tasks, width, frameNow(), false))
	if len(rows) != 2+len(tasks)+3 {
		t.Fatalf("box has %d rows, want %d", len(rows), 2+len(tasks)+3)
	}
	for i, it := range tasks {
		cells := []rune(rows[2+i])
		line := string(cells[2 : len(cells)-2])
		if w := Cells(line); w != inner {
			t.Errorf("%s: content is %d cells, want %d", it.ID, w, inner)
		}
		title := boxCell(t, line, ticketGlyphCells+l.id, l.title)
		if !strings.HasSuffix(title, "…") {
			t.Errorf("%s: title %q is not cut with an ellipsis", it.ID, title)
		}
		for j, name := range ticketStageNames {
			want := strings.TrimSpace(stageCell(it, name, frameNow()).text)
			if got := boxCell(t, line, starts[j], l.stages[j]); got != want {
				t.Errorf("%s: %s cell = %q, want %q", it.ID, name, got, want)
			}
		}
		if want := totalCell(it, frameNow()); boxCell(t, line, totalAt, l.total) != want {
			t.Errorf("%s: total = %q, want %q", it.ID, boxCell(t, line, totalAt, l.total), want)
		}
	}
}

// TestTicketsBoxSpecSpan: a spec task draws one span of its stages over the
// whole stage width, plan and children included, as the grid does. The span's
// glyphs carry no colour of their own: no frame shows a spec task.
func TestTicketsBoxSpecSpan(t *testing.T) {
	s := specSnapshot()
	tasks := ticketsTasks(s)
	const width = 110
	rows := plainBox(ticketsBox(s, tasks, width, frameNow(), false))
	for i, line := range rows {
		if w := Cells(line); w != width {
			t.Errorf("row %d is %d cells, want %d: %q", i, w, width, line)
		}
	}
	span := "plan ✓ · children ▸ (2/3) · land ·"
	if !strings.Contains(rows[2], span) {
		t.Errorf("the spec row %q does not hold the span %q", rows[2], span)
	}
	if !strings.Contains(rows[2], "T-9") || !strings.Contains(rows[2], "5m09") {
		t.Errorf("the spec row lost its id or its total: %q", rows[2])
	}
	if strings.Contains(rows[2], "–") {
		t.Errorf("the spec row draws stage cells instead of the span: %q", rows[2])
	}
}

// TestTicketsBoxCompactHasNoLegend: a compact frame draws neither the blank row
// nor the legend (Q9).
func TestTicketsBoxCompactHasNoLegend(t *testing.T) {
	s := mainTicketsSnap()
	tasks := ticketsTasks(s)
	full := plainBox(ticketsBox(s, tasks, 110, wideNow(), false))
	compact := plainBox(ticketsBox(s, tasks, 110, wideNow(), true))
	if len(full) != len(compact)+2 {
		t.Fatalf("full box has %d rows, compact %d, want two more", len(full), len(compact))
	}
	blank, legend := full[len(full)-3], full[len(full)-2]
	cells := []rune(blank)
	if strings.TrimSpace(string(cells[2:len(cells)-2])) != "" {
		t.Errorf("the row above the legend is not blank: %q", blank)
	}
	if !strings.Contains(legend, ticketLegend) {
		t.Errorf("legend row %q does not hold the legend", legend)
	}
	want := append(slices.Clone(full[:len(full)-3]), full[len(full)-1])
	if !slices.Equal(compact, want) {
		t.Errorf("compact box =\n%s\nwant\n%s", strings.Join(compact, "\n"), strings.Join(want, "\n"))
	}
}

// TestTicketsBoxTitleCount: the title says how many tasks the box draws.
func TestTicketsBoxTitleCount(t *testing.T) {
	one := board.Snapshot{Groups: []board.Group{{Name: board.GroupWorking, Items: []board.Item{{
		ID: "T-1", Title: "the only task", Tier: "one-shot", Status: "working",
		Created: frameNow(),
		Stages:  []board.Stage{waitingStage("write"), waitingStage("land")},
	}}}}}
	cases := []struct {
		name string
		snap board.Snapshot
		want string
	}{
		{"one task", one, "tickets · 1 open"},
		{"the busy frame", busyTicketsSnap(), "tickets · 6 open"},
	}
	for _, c := range cases {
		rows := ticketsBox(c.snap, ticketsTasks(c.snap), 110, frameNow(), false)
		if len(rows) == 0 {
			t.Fatalf("%s: no box", c.name)
		}
		if got := plainText(rows[0].parts); !strings.Contains(got, c.want) {
			t.Errorf("%s: top row %q does not say %q", c.name, got, c.want)
		}
	}
}

// TestTicketsBoxColor: the box's colours leave its text alone, and the title,
// the border, the header and the legend get their styles.
func TestTicketsBoxColor(t *testing.T) {
	s := mainTicketsSnap()
	rows := ticketsBox(s, ticketsTasks(s), 110, wideNow(), false)
	for i, r := range rows {
		plain := plainText(r.parts)
		if got := sgrRE.ReplaceAllString(fit(r.parts, 110, true), ""); got != plain {
			t.Errorf("row %d: colours change the text\n got: %q\nwant: %q", i, got, plain)
		}
	}
	top, bottom := rows[0], rows[len(rows)-1]
	if !hasPart(top.parts, "tickets", bold) {
		t.Errorf("the title is not bold: %q", top.parts)
	}
	if !hasPart(top.parts, " · 2 open", dim) {
		t.Errorf("the task count is not dim: %q", top.parts)
	}
	for _, p := range append(slices.Clone(top.parts), bottom.parts...) {
		border := strings.HasPrefix(p.text, "╭") || strings.HasPrefix(p.text, "╮") ||
			strings.HasPrefix(p.text, "╰") || strings.HasPrefix(p.text, "╯") ||
			strings.HasPrefix(p.text, "─")
		if border && p.sgr != dim {
			t.Errorf("border piece %q is %q, want dim", p.text, p.sgr)
		}
	}
	for _, p := range rows[1].parts {
		if p.sgr != dim {
			t.Errorf("header piece %q is %q, want dim", p.text, p.sgr)
		}
	}
	if legend := rows[len(rows)-2]; !hasPart(legend.parts, ticketLegend, dim) {
		t.Errorf("the legend is not dim: %q", legend.parts)
	}
	// The total keeps the row's colour without the bold of the glyph and the
	// id: T-571's row is red bold, its total red alone.
	totals := []struct{ bold, want string }{
		{ticketRed, "\x1b[31m"},
		{ticketCyan, "\x1b[36m"},
		{ticketYellow, "\x1b[33m"},
		{green, green},
	}
	for _, c := range totals {
		if got := ticketTotalSGR(c.bold); got != c.want {
			t.Errorf("ticketTotalSGR(%q) = %q, want %q", c.bold, got, c.want)
		}
	}
	if got := rowPart(t, rows[2].parts, "■ "); got.sgr != ticketRed {
		t.Errorf("the glyph is %q, want the row colour %q", got.sgr, ticketRed)
	}
	if got := rowPart(t, rows[2].parts, " 30m13"); got.sgr != "\x1b[31m" {
		t.Errorf("the total is %q, want the row colour without bold", got.sgr)
	}
}

// TestTicketsBoxOverflowKeepsTitleCell (T-619, D-726): when the columns need
// more cells than the smallest box has, they take every cell the title can give
// up, the title keeps one cell, and every cell that no longer fits is cut
// inside its own column. With a 10000h00 stage time the spare runs out exactly
// at the land column, so the total is the cut cell; a wider time cuts the last
// stage cells too.
func TestTicketsBoxOverflowKeepsTitleCell(t *testing.T) {
	now := wideNow()
	const inner, width = 93, 97
	cases := []struct {
		name      string
		stage     time.Duration
		total     time.Duration
		cutStages bool
	}{
		{"a 10000h00 stage time", 10000 * time.Hour, 70000 * time.Hour, false},
		{"a 100000h00 stage time", 100000 * time.Hour, 700000 * time.Hour, true},
	}
	for _, c := range cases {
		it := board.Item{
			ID: "T-1", Title: "a title with no cells left", Tier: "reviewed", Status: "working",
			Created: now.Add(-c.total),
			Brief:   doneStage("brief", now.Add(-c.stage), c.stage),
			Stages: []board.Stage{
				doneStage("write", now.Add(-c.stage), c.stage),
				doneStage("test", now.Add(-c.stage), c.stage),
				doneStage("review", now.Add(-c.stage), c.stage),
				doneStage("fix", now.Add(-c.stage), c.stage),
				doneStage("verify", now.Add(-c.stage), c.stage),
				doneStage("land", now.Add(-c.stage), c.stage),
			},
		}
		tasks := []board.Item{it}
		l, ok := ticketLayout(tasks, inner, now)
		if !ok {
			t.Fatalf("%s: ticketLayout(%d) says the box does not fit", c.name, inner)
		}
		if l.title != 1 {
			t.Errorf("%s: title column = %d, want 1", c.name, l.title)
		}
		rows := plainBox(ticketsBox(board.Snapshot{}, tasks, width, now, false))
		starts, totalAt := ticketColumnStarts(l)
		cut := 0
		for i, line := range rows {
			if w := Cells(line); w != width {
				t.Errorf("%s: row %d is %d cells, want %d: %q", c.name, i, w, width, line)
			}
		}
		header, task := []rune(rows[1]), []rune(rows[2])
		headerLine := string(header[2 : len(header)-2])
		taskLine := string(task[2 : len(task)-2])
		for j, name := range ticketStageNames {
			if got := boxCell(t, headerLine, starts[j], l.stages[j]); got != name {
				t.Errorf("%s: header %s cell = %q, want %q", c.name, name, got, name)
			}
			want := strings.TrimSpace(stageCell(it, name, now).text)
			got := boxCell(t, taskLine, starts[j], l.stages[j])
			if Cells(want) <= l.stages[j]-1 {
				if got != want {
					t.Errorf("%s: %s cell = %q, want %q", c.name, name, got, want)
				}
				continue
			}
			cut++
			if !strings.HasSuffix(got, "…") {
				t.Errorf("%s: %s cell %q is cut without an ellipsis", c.name, name, got)
			}
		}
		if (cut > 0) != c.cutStages {
			t.Errorf("%s: %d stage cells are cut, want cut = %v", c.name, cut, c.cutStages)
		}
		// The brief widens first, so it keeps its whole cell.
		if got, want := boxCell(t, taskLine, starts[0], l.stages[0]), "✓ "+ticketDur(c.stage); got != want {
			t.Errorf("%s: brief cell = %q, want the whole %q", c.name, got, want)
		}
		// The row ends with the total column: boxRow cut nothing.
		if totalAt+l.total != inner {
			t.Errorf("%s: the total column ends at %d, want %d", c.name, totalAt+l.total, inner)
		}
		total := boxCell(t, taskLine, totalAt, l.total)
		if !strings.HasSuffix(total, "…") {
			t.Errorf("%s: total %q is not cut", c.name, total)
		}
		if got := string([]rune(taskLine)[totalAt:]); got != strings.Repeat(" ", l.total-Cells(total))+total {
			t.Errorf("%s: the row does not end with the total column: %q", c.name, got)
		}
	}
}
