package draw

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The needs-you box is the approved frame's red box above the tickets box: one
// item per open decision, with its question and answer command, and one per task
// that waits for the user, with why it stopped and the command that moves it on.
// These are the wide forms; the narrow ones live in render_needs_narrow.go, and
// RenderView draws this box right after the hold line and the stale marker and
// above the tickets or card box, so every row here is a pure function of the
// snapshot, the width and the clock.
//
// The forms are the mockup's (D-628 Main and Busy, BL4 "Mockup rows"). The stop's
// source picks one of two shapes for the same status: a stop `anjir2 stop` wrote
// shows its clock and a cause row, a stop the flow wrote puts the cause in the
// head. A value the board does not know is left out, never faked.

// needsWhyMax is the most rows a why block takes.
const needsWhyMax = 3

// needsGutter is the blank column the wrapped text of an item is indented to.
const needsGutter = "        "

// needsForm is the shape a needs item's task takes.
type needsForm int

const (
	// needsFormFlow is a stop the flow wrote: the cause sits in the head.
	needsFormFlow needsForm = iota
	// needsFormUser is a stop `anjir2 stop` wrote: the cause gets a row.
	needsFormUser
	// needsFormAPI is a task the flow stopped on an API error: it resumes when
	// the provider answers, so no command is drawn.
	needsFormAPI
	// needsFormApply is a refused or broken apply.
	needsFormApply
)

// needsBox draws the needs-you box of a frame of width cells: a red box with one
// item per open decision and one per task of NEEDS YOU, a blank row between two
// items, and nil when nothing waits for the user. now sets the decisions' ages
// and the tasks' totals. A box narrower than wideWidth draws the narrow forms of
// render_needs_narrow.go.
func needsBox(s board.Snapshot, width int, now time.Time) []row {
	tasks := needsTasks(s)
	waits := needsSeatWaits(s)
	if len(s.Questions) == 0 && len(tasks) == 0 && len(waits) == 0 {
		return nil
	}
	idcol := needsIDColumn(s, tasks)
	title := []part{
		{"! needs you", ticketRed},
		{" ─ " + needsCounts(len(s.Questions), len(tasks), len(waits)), red},
	}

	items := make([][]row, 0, len(s.Questions)+len(tasks)+len(waits))
	narrow := width < wideWidth
	for i, line := range s.Questions {
		var asked time.Time
		if i < len(s.Asked) {
			asked = s.Asked[i]
		}
		var item []row
		room, indent := needsTextRoom(width), part{needsGutter, ""}
		if narrow {
			item = narrowNeedsDecisionRows(line, asked, width, now)
			room, indent = narrowNeedsQuestionRoom(width), part{"  ", ""}
		} else {
			item = needsDecisionRows(line, asked, width, idcol, now)
		}
		details := ""
		if i < len(s.Details) {
			details = s.Details[i]
		}
		items = append(items, append(item, needsDetailsRows(details, room, width, indent)...))
	}
	for _, it := range tasks {
		if narrow {
			items = append(items, narrowNeedsTaskRows(it, width, now))
		} else {
			items = append(items, needsTaskRows(it, width, idcol, now))
		}
	}
	for _, l := range waits {
		items = append(items, needsWaitRows(l, width))
	}

	rows := []row{boxTop(title, width, red)}
	for i, item := range items {
		if i > 0 {
			rows = append(rows, boxRow(nil, width, red))
		}
		rows = append(rows, item...)
	}
	return append(rows, boxBottom(width, red))
}

// needsTasks is the tasks of NEEDS YOU in the box's order: by their row's rank
// and then by id, the order taskItems gives the frame's tasks.
func needsTasks(s board.Snapshot) []board.Item {
	var tasks []board.Item
	for _, g := range s.Groups {
		if g.Name == board.GroupNeeds {
			tasks = append(tasks, g.Items...)
		}
	}
	slices.SortStableFunc(tasks, func(a, b board.Item) int {
		if r := rowRank(a) - rowRank(b); r != 0 {
			return r
		}
		return board.IDCmp(a.ID, b.ID)
	})
	return tasks
}

// needsCounts is the title's count part: the non-zero counts, decisions first,
// then stops, then the seats whose dialog waits.
func needsCounts(decisions, stops, dialogs int) string {
	var counts []string
	if decisions > 0 {
		counts = append(counts, needsCountWord(decisions, "decision", "decisions"))
	}
	if stops > 0 {
		counts = append(counts, needsCountWord(stops, "stop", "stops"))
	}
	if dialogs > 0 {
		counts = append(counts, needsCountWord(dialogs, "dialog", "dialogs"))
	}
	return strings.Join(counts, " · ")
}

// needsCountWord is "1 stop" for one and "2 stops" for any other count.
func needsCountWord(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// needsIDColumn is the width of the box's id column: the glyph, a blank, the
// longest item id and two blanks, so every title starts at the same cell.
func needsIDColumn(s board.Snapshot, tasks []board.Item) int {
	n := 0
	for _, line := range s.Questions {
		n = max(n, Cells(needsDecisionID(line)))
	}
	for _, it := range tasks {
		n = max(n, Cells(sanitize(it.ID)))
	}
	return n + 4
}

// needsDecisionID is a decision line's id: its first word, "D-614" for
// `D-614 <question>`.
func needsDecisionID(line string) string {
	id, _, _ := strings.Cut(sanitize(line), " ")
	return id
}

// needsHead is the head row of an item: the glyph and the id in the id column,
// the title, and the right group at the inner end of the box. The title is cut
// with "…" so two blanks stay before the right group.
func needsHead(glyph, sgr, id, title, titleSGR string, right []part, width, idcol int) []part {
	inner := max(width-4, 0)
	head := []part{{glyph + " " + sanitize(id), sgr}}
	if pad := idcol - Cells(glyph+" "+sanitize(id)); pad > 0 {
		head = append(head, part{strings.Repeat(" ", pad), ""})
	}
	room := max(inner-idcol-partsWidth(right)-2, 0)
	title = cutCellsEll(sanitize(title), room)
	head = append(head, part{title, titleSGR})
	if pad := room - Cells(title); pad > 0 {
		head = append(head, part{strings.Repeat(" ", pad), ""})
	}
	head = append(head, part{"  ", ""})
	return append(head, right...)
}

// needsDecisionRows is one open decision: its head, the question under it and
// the exact answer command.
func needsDecisionRows(line string, asked time.Time, width, idcol int, now time.Time) []row {
	id := needsDecisionID(line)
	question := strings.TrimSpace(strings.TrimPrefix(sanitize(line), id))
	var right []part
	if age := needsAge(asked, now); age != "" {
		right = []part{{age, dim}}
	}
	rows := []row{boxRow(needsHead("?", ticketRed, id, "decision waits for you", bold, right, width, idcol), width, red)}
	for _, chunk := range wrapWhole(question, needsTextRoom(width)) {
		rows = append(rows, boxRow([]part{{needsGutter, ""}, {chunk, ""}}, width, red))
	}
	return append(rows, boxRow([]part{
		{"  answer ", dim},
		{`anjir2 decision answer ` + id + ` "<answer>" --by user`, ticketCyan},
	}, width, red))
}

// needsDetailsRows is the details block under a question's answer command:
// every stored line on its own row or rows, wrapped at the box's text room
// behind the item's indent. An empty line inside the text is one empty box
// row; empty lines at the start and the end are dropped. Nothing is cut.
func needsDetailsRows(details string, room int, width int, indent part) []row {
	if details == "" {
		return nil
	}
	lines := strings.Split(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(details), "\n")
	clean := make([]string, len(lines))
	blank := make([]bool, len(lines))
	first, last := -1, -1
	for i, line := range lines {
		clean[i] = sanitize(line)
		blank[i] = strings.TrimSpace(clean[i]) == ""
		if !blank[i] {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return nil
	}
	var rows []row
	for i := first; i <= last; i++ {
		if blank[i] {
			rows = append(rows, boxRow([]part{indent, {"", ""}}, width, red))
			continue
		}
		for _, chunk := range wrapWhole(clean[i], room) {
			rows = append(rows, boxRow([]part{indent, {chunk, ""}}, width, red))
		}
	}
	return rows
}

// needsAge is how long ago a decision was asked: minutes under an hour, hours
// under two days, days from there. Empty when the board does not know the time.
func needsAge(asked, now time.Time) string {
	if asked.IsZero() {
		return ""
	}
	d := max(now.Sub(asked), 0)
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	}
	return fmt.Sprintf("%dd ago", int(d/(24*time.Hour)))
}

// needsTaskRows is one task that waits for the user: its head, why it waits, its
// cause when the form has a cause row, and the command that moves it on.
func needsTaskRows(it board.Item, width, idcol int, now time.Time) []row {
	glyph, sgr := rowGlyph(it)
	stage := needsStage(it)
	right, form := needsTaskForm(it, stage, now)
	rows := []row{boxRow(needsHead(glyph, sgr, it.ID, it.Title, bold, right, width, idcol), width, red)}
	rows = append(rows, needsWhyRows(it.Stop.Why, width)...)
	rows = append(rows, needsBriefRows(it.BriefRounds, width)...)
	switch form {
	case needsFormUser:
		rows = append(rows, needsCauseRow(it.Stop, width), needsNextRow(it, stage, width))
	case needsFormFlow:
		rows = append(rows, needsNextRow(it, stage, width))
	case needsFormApply:
		rows = append(rows, needsApplyNextRow(it, width))
	}
	return rows
}

// needsStage is the name of the stage the task stopped at, "" when the flow left
// no failed stage.
func needsStage(it board.Item) string {
	if st, ok := failedStage(it); ok {
		return sanitize(st.Name)
	}
	return ""
}

// needsTaskForm is the task's form and the right group of its head row: the first
// rule that holds decides it. The total is left out when the ledger gives no
// creation time, the stage when no stage failed, the cause when the flow
// recorded none.
func needsTaskForm(it board.Item, stage string, now time.Time) ([]part, needsForm) {
	total := totalCell(it, now)
	cause := sanitize(it.Stop.Cause)
	switch {
	case landFailed(it):
		right := []part{{"apply stopped", ticketRed}}
		if strings.HasPrefix(sanitize(it.Stop.Why), "apply refused: ") {
			right = append(right, part{" · main checkout untouched", dim})
		}
		return right, needsFormApply
	case it.Stop.From == "stop":
		right := []part{{needsStopText("stopped", stopClock(it.Stop, now), stage), ticketRed}}
		if total != "" {
			right = append(right, part{" · after " + total, dim})
		}
		return right, needsFormUser
	case it.Stop.From == "api-block":
		right := []part{{needsStopText("api error", "", stage), ticketRed}}
		if total != "" {
			right = append(right, part{" · " + total, dim})
		}
		return right, needsFormAPI
	}
	right := []part{{needsStopText("stopped", "", stage), ticketRed}}
	detail := ""
	if cause != "" {
		detail = " · cause " + cause
	}
	if total != "" {
		detail += " · " + total
	}
	if detail != "" {
		right = append(right, part{detail, dim})
	}
	return right, needsFormFlow
}

// stopClock is the time a stop happened, in now's zone: "05:39". Empty when the
// ledger does not know it.
func stopClock(st board.Stop, now time.Time) string {
	if st.At.IsZero() {
		return ""
	}
	return st.At.In(now.Location()).Format("15:04")
}

// needsStopText is the red phrase of a head row: its words, the stop's clock when
// it has one and the stage the task stopped at.
func needsStopText(words, clock, stage string) string {
	text := words
	if clock != "" {
		text += " " + clock
	}
	if stage != "" {
		text += " at " + stage
	}
	return text
}

// needsSeatWaits is the seat waits of every NEEDS YOU group, the rows the
// strip's needsCount counts: each a seat whose pane holds a dialog (board
// seatWaits).
func needsSeatWaits(s board.Snapshot) []board.Line {
	var waits []board.Line
	for _, g := range s.Groups {
		if g.Name == board.GroupNeeds {
			waits = append(waits, g.Waits...)
		}
	}
	return waits
}

// needsWaitRows is one seat that waits for the user on a dialog: the "!" glyph
// and the snapshot's text, wrapped at the box's inner width under a two-cell
// indent. A word wider than that room, such as a long pane id in a narrow box,
// is broken across rows, never cut. Every width draws this one form.
func needsWaitRows(l board.Line, width int) []row {
	lines := wrapWhole(sanitize(l.Text), max(width-6, 1))
	rows := make([]row, 0, len(lines))
	for i, line := range lines {
		lead := part{"  ", ""}
		if i == 0 {
			lead = part{"! ", ticketRed}
		}
		rows = append(rows, boxRow([]part{lead, {line, ""}}, width, red))
	}
	return rows
}

// needsWhyRows is the why block: the label and the reason, wrapped at the box's
// text column, at most needsWhyMax rows. The last row takes everything left, cut
// by cells with "…".
func needsWhyRows(why string, width int) []row {
	why = strings.TrimSpace(sanitize(why))
	if why == "" {
		return nil
	}
	room := needsTextRoom(width)
	lines := wrapGreedy(why, room)
	if len(lines) > needsWhyMax {
		lines = append(lines[:needsWhyMax-1], cutCellsEll(strings.Join(lines[needsWhyMax-1:], " "), room))
	}
	rows := make([]row, 0, len(lines))
	for i, line := range lines {
		label := part{needsGutter, ""}
		if i == 0 {
			label = part{"  why   ", dim}
		}
		rows = append(rows, boxRow([]part{label, {line, ""}}, width, red))
	}
	return rows
}

// needsBriefRows is the brief-round row for a task that waits in its brief
// round: the dim label and the sanitized text wrapped at the box's text
// column, every line shown. The first line takes the label of needsGutter's
// width, the following lines sit under the gutter. An empty text draws no row.
func needsBriefRows(text string, width int) []row {
	text = sanitize(text)
	if text == "" {
		return nil
	}
	lines := wrapWhole(text, needsTextRoom(width))
	rows := make([]row, 0, len(lines))
	for i, line := range lines {
		label := part{needsGutter, ""}
		if i == 0 {
			label = part{"  brief ", dim}
		}
		rows = append(rows, boxRow([]part{label, {line, ""}}, width, red))
	}
	return rows
}

// needsCauseRow is the cause row of the user form: the cause the flow recorded,
// the gloss of a stop from outside the flow, the kept worktree and the checkpoint
// the next continue picks up.
func needsCauseRow(st board.Stop, width int) row {
	cause := sanitize(st.Cause)
	if cause == "" || cause == "unset" {
		cause = "not set"
	}
	parts := []part{{"  cause ", dim}, {cause, yellow}}
	if cause == "outside" {
		parts = append(parts, part{" (stopped from outside the flow)", ""})
	}
	if st.WorktreeKept {
		parts = append(parts, part{" · worktree kept", dim})
	}
	if tip := cutCells(sanitize(st.Tip), 7); tip != "" {
		text := " · tip " + tip
		if stage := sanitize(st.TipStage); stage != "" {
			text += " " + stage
		}
		parts = append(parts, part{text + " ✓", dim})
	}
	return boxRow(parts, width, red)
}

// needsNextRow is the next row of a stop: the command that continues the task and
// the one that closes it.
func needsNextRow(it board.Item, stage string, width int) row {
	id := sanitize(it.ID)
	pick := "  picks it up"
	if stage != "" {
		pick += " at " + stage
	}
	return boxRow([]part{
		{"  next  ", dim},
		{"anjir2 continue " + id, ticketCyan},
		{pick, ""},
		{"      ", ""},
		{"anjir2 close " + id, ticketCyan},
		{"  ends it", ""},
	}, width, red)
}

// needsApplyNextRow is the next row of a refused or broken apply: the command that
// shows the task, and what to do with it.
func needsApplyNextRow(it board.Item, width int) row {
	then := "  read why it stopped, then continue or close"
	if strings.Contains(sanitize(it.Stop.Why), "found conflicts") {
		then = "  read the conflict, then continue or close"
	}
	return boxRow([]part{
		{"  next  ", dim},
		{"anjir2 show " + sanitize(it.ID), ticketCyan},
		{then, ""},
	}, width, red)
}

// needsTextRoom is the width a wrapped text has in a box of width cells.
func needsTextRoom(width int) int {
	return max(width-4-Cells(needsGutter), 1)
}

// wrapWhole is wrapGreedy with a word wider than room broken across lines. A rune
// wider than room, which needs a room of one cell, ends the breaking of its word:
// the rest stays on one line, which boxRow cuts.
func wrapWhole(text string, room int) []string {
	room = max(room, 1)
	var lines []string
	for _, line := range wrapGreedy(text, room) {
		for Cells(line) > room {
			head := cutCells(line, room)
			if head == "" {
				break // a rune wider than the room
			}
			lines = append(lines, head)
			line = strings.TrimPrefix(line, head)
		}
		lines = append(lines, line)
	}
	return lines
}

// wrapGreedy breaks text into lines of at most room cells at its spaces, as many
// words on a line as fit. A word wider than room gets a line of its own, so only
// the caller's cut ever shortens it.
func wrapGreedy(text string, room int) []string {
	room = max(room, 1)
	var lines []string
	var line string
	for _, word := range strings.Fields(text) {
		switch {
		case line == "":
			line = word
		case Cells(line)+1+Cells(word) <= room:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}
