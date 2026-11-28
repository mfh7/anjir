package draw

import (
	"slices"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// stageNames are the grid's stage columns, in flow order.
var stageNames = [stageCount]string{"write", "test", "review", "fix", "verify", "land"}

const stageCount = 6

const (
	// minTitle is the narrowest title column the grid allows. A pane too
	// narrow for the grid with a title of this many cells gets the by-name
	// rows.
	minTitle = 20
	// gridColumnGap is the space between two grid columns other than the
	// stage columns.
	gridColumnGap = 2
	// tierTextMax is the most cells an unknown tier takes: the width of
	// "one-shot", so a known tier word is never cut.
	tierTextMax = 8
)

// gridLayout is the width of each grid column, in cells.
type gridLayout struct {
	id, title, tier, time int
	stages                [stageCount]int
}

// newGridLayout measures the columns of the grid over its tasks: the longest
// id (at least "task"), the longest tier word (at least "tier"), the longest
// elapsed time (at least "time"), and a stage column per stage name.
func newGridLayout(tasks []board.Item, now time.Time) gridLayout {
	l := gridLayout{id: runeLen("task"), tier: runeLen("tier"), time: runeLen("time")}
	for i, name := range stageNames {
		l.stages[i] = runeLen(name)
	}
	for _, it := range tasks {
		l.id = max(l.id, Cells(sanitize(it.ID)))
		l.tier = max(l.tier, Cells(tierCell(it)))
		l.time = max(l.time, Cells(elapsed(it, now)))
	}
	return l
}

// stageSpan is the width of all six stage columns and the space between them.
func (l gridLayout) stageSpan() int {
	n := len(stageNames) - 1
	for _, w := range l.stages {
		n += w
	}
	return n
}

// fixed is the width of the grid without its title column: its columns and the
// four gaps, after the id, the title, the tier and the stages.
func (l gridLayout) fixed() int {
	return l.id + l.tier + l.stageSpan() + l.time + 4*gridColumnGap
}

// gridWidth is the narrowest line the grid takes: its fixed columns and a
// title of minTitle. It is the one place that adds that number up; a frame
// narrower than this draws the by-name rows.
func gridWidth(tasks []board.Item, now time.Time) int {
	return newGridLayout(tasks, now).fixed() + minTitle
}

// tierCell is the tier column of a grid row: the full word of a known tier,
// "-" for none, else the stored text cut to tierTextMax.
func tierCell(it board.Item) string {
	switch tier := sanitize(it.Tier); tier {
	case "one-shot", "reviewed", "spec":
		return tier
	case "":
		return "-"
	default:
		return cutCellsEll(tier, tierTextMax)
	}
}

// gridColumns decides the layout of the task rows: the grid when the frame is
// wide enough for it and the height is not compact, else the by-name rows.
func gridColumns(tasks []board.Item, width int, now time.Time, compact bool) (gridLayout, bool) {
	if compact || width < gridWidth(tasks, now) {
		return gridLayout{}, false
	}
	l := newGridLayout(tasks, now)
	l.title = width - l.fixed()
	return l, true
}

// taskItems is the tasks the frame's body draws, in order: the tasks of NEEDS
// YOU, WORKING and READY by their row's rank (■, ✗, ▸, ↻, ◆) and then by id, so
// the box and the by-name rows show the same order at every width (Q2, Q3). An
// idle board draws its last finished tasks, and says so.
func taskItems(s board.Snapshot) (items []board.Item, idle bool) {
	var needs, working, ready []board.Item
	for _, g := range s.Groups {
		switch g.Name {
		case board.GroupNeeds:
			needs = g.Items
		case board.GroupWorking:
			working = g.Items
		case board.GroupReady:
			ready = g.Items
		}
	}
	if len(needs)+len(working)+len(ready) == 0 {
		return s.FlowLast, true
	}
	items = slices.Concat(needs, working, ready)
	slices.SortStableFunc(items, func(a, b board.Item) int {
		if r := rowRank(a) - rowRank(b); r != 0 {
			return r
		}
		return board.IDCmp(a.ID, b.ID)
	})
	return items, false
}

// taskRows draws the tasks of a frame: the grid when it fits, else one row per
// task with its current stage by name, each followed by its "└" row.
func taskRows(s board.Snapshot, tasks []board.Item, width int, now time.Time, compact, idle bool, sel string) []row {
	gutter := 0
	if sel != "" {
		gutter = markWidth
	}
	var rows []row
	if l, ok := gridColumns(tasks, width-gutter, now, compact); ok {
		rows = append(rows, gridHeader(l, gutter, idle))
		for _, it := range tasks {
			rows = append(rows, itemRow(gridMainRow(it, l, now, idle), it.ID, sel))
			if jr, ok := joinRow(s, it, gutter+l.id+gridColumnGap, width, idle); ok {
				rows = append(rows, jr)
			}
		}
		return rows
	}
	cols := nameColumns(tasks, now)
	for _, it := range tasks {
		rows = append(rows, itemRow(nameMainRow(it, cols, width-gutter, now, idle), it.ID, sel))
		if jr, ok := joinRow(s, it, gutter+Cells(sanitize(it.ID))+1, width, idle); ok {
			rows = append(rows, jr)
		}
	}
	return rows
}

// gridHeader is the grid's one header row. It gets the same two-cell gutter as
// the task rows when one is selected, and it is dim on an idle board like
// every other part of it.
func gridHeader(l gridLayout, gutter int, idle bool) row {
	parts := []part{
		{gutterText(gutter) + padCells("task", l.id), bold},
		{strings.Repeat(" ", gridColumnGap), ""},
		{padCells("title", l.title), bold},
		{strings.Repeat(" ", gridColumnGap), ""},
		{padCells("tier", l.tier), bold},
		{strings.Repeat(" ", gridColumnGap), ""},
		{strings.Join(stageNames[:], " "), bold},
		{strings.Repeat(" ", gridColumnGap), ""},
		{padLeft("time", l.time), bold},
	}
	r := row{parts: trimParts(parts)}
	if idle {
		r.parts = dimParts(r.parts)
	}
	return r
}

// gridMainRow is one task's grid row.
func gridMainRow(it board.Item, l gridLayout, now time.Time, idle bool) row {
	span := l.stageSpan()
	parts := []part{
		{padCells(sanitize(it.ID), l.id), bold},
		{strings.Repeat(" ", gridColumnGap), ""},
		{padCells(cutCellsEll(sanitize(it.Title), l.title), l.title), ""},
		{strings.Repeat(" ", gridColumnGap), ""},
		{padCells(tierCell(it), l.tier), ""},
		{strings.Repeat(" ", gridColumnGap), ""},
	}
	if it.Tier == "spec" && len(it.Stages) > 0 {
		parts = append(parts, part{padCells(cutCellsEll(specSpan(it), span), span), ""})
	} else {
		for i, name := range stageNames {
			if i > 0 {
				parts = append(parts, part{" ", ""})
			}
			parts = append(parts, gridStageCell(it, name, l.stages[i]))
		}
	}
	parts = append(parts,
		part{strings.Repeat(" ", gridColumnGap), ""},
		part{padLeft(elapsed(it, now), l.time), dim},
	)
	if idle {
		return row{parts: dimParts(trimParts(parts))}
	}
	return row{parts: trimParts(parts)}
}

// gridStageCell is one stage cell of a task: the symbol on the middle cell of
// the column, "-" when the task has no such stage yet.
func gridStageCell(it board.Item, name string, width int) part {
	text, sgr := "-", dim
	for _, st := range it.Stages {
		if st.Name != name {
			continue
		}
		text, sgr = stageMark(st)
		break
	}
	return part{centerCell(text, width), sgr}
}

// stageMark is the one-cell symbol and the colour of a stage: a review that
// ended blocking shows "✗" in red.
func stageMark(st board.Stage) (mark, sgr string) {
	if st.Name == "review" && st.State == board.StateDone && st.Note == "blocking" {
		return "✗", red
	}
	return stageSymbol(st.State), stageSGR(st.State)
}

// specSpan is the spec tier's stage span: its stages as one text, joined by
// " · ".
func specSpan(it board.Item) string {
	texts := make([]string, 0, len(it.Stages))
	for _, st := range it.Stages {
		texts = append(texts, stageText(st))
	}
	return strings.Join(texts, " · ")
}

// nameLayout is the width of the stage and the time column of the by-name
// rows.
type nameLayout struct{ stage, time int }

// nameColumns measures the by-name columns over its tasks: the longest current
// stage name and the longest elapsed time.
func nameColumns(tasks []board.Item, now time.Time) nameLayout {
	l := nameLayout{stage: 1} // "-" when a task has no stages
	for _, it := range tasks {
		if st, ok := board.CurrentStage(it.Stages); ok {
			l.stage = max(l.stage, runeLen(sanitize(st.Name)))
		}
		l.time = max(l.time, Cells(elapsed(it, now)))
	}
	return l
}

// nameMainRow is one task's by-name row: "<id> <symbol> <stage>  <title>
// <time>". The stage is padded to the longest current stage name, the title is
// cut with "…" and padded, so the times line up at the end.
func nameMainRow(it board.Item, cols nameLayout, width int, now time.Time, idle bool) row {
	id := sanitize(it.ID)
	mark, sgr, stage := "-", dim, "-"
	if st, ok := board.CurrentStage(it.Stages); ok {
		mark, sgr = stageMark(st)
		stage = sanitize(st.Name)
	}
	head := []part{
		{id, bold},
		{" ", ""},
		{mark, sgr},
		{" " + padCells(stage, cols.stage), sgr},
		{"  ", ""},
	}
	used := Cells(id) + 3 + cols.stage + gridColumnGap
	if cols.time > 0 {
		used += gridColumnGap + cols.time
	}
	titleRoom := width - used
	var parts []part
	parts = append(parts, head...)
	if titleRoom > 0 {
		parts = append(parts, part{padCells(cutCellsEll(sanitize(it.Title), titleRoom), titleRoom), ""})
	}
	if el := elapsed(it, now); el != "" {
		parts = append(parts, part{strings.Repeat(" ", gridColumnGap), ""}, part{padLeft(el, cols.time), dim})
	}
	if idle {
		return row{parts: dimParts(trimParts(parts))}
	}
	return row{parts: trimParts(parts)}
}

// joinRow is the "└" row of a task: its seat, actor and model from the team
// member that works on it, else from its run, and the stage it is at. A
// stopped or api-block task says why it waits instead. The row is indented
// under the task's title (grid) or symbol (by-name). An idle board has none.
func joinRow(s board.Snapshot, it board.Item, indent, width int, idle bool) (row, bool) {
	if idle {
		return row{}, false
	}
	text := joinIndent(indent) + "└ "
	if routedStop(it) {
		// A routed stop waits for the manager, not the user: no NEEDS YOU colour.
		return row{parts: []part{{cutCellsEll(text+"stopped, routed "+sanitize(it.Route), width), ""}}, drop: dropJoinRow, id: it.ID}, true
	}
	if waitsForYou(it) {
		label := "stopped: "
		if it.Line.Kind == "api-block" {
			label = "api-block: "
		}
		return row{parts: []part{{cutCellsEll(text+label+sanitize(it.Line.Text), width), groupSGR[board.GroupNeeds]}}, drop: dropJoinRow, id: it.ID}, true
	}
	who, ok := joinWho(s, it)
	if !ok {
		return row{}, false
	}
	text += who
	if st, ok := board.CurrentStage(it.Stages); ok {
		text += " · " + stageNow(st)
	}
	return row{parts: []part{{cutCellsEll(text, width), ""}}, drop: dropJoinRow, id: it.ID}, true
}

// waitsForYou reports whether a task waits for the user: it is stopped, or an
// API call of its run is blocked.
func waitsForYou(it board.Item) bool {
	return it.Status == "stopped" || it.Line.Kind == "api-block"
}

// routedStop reports whether a stopped task has a route: the board put it in
// WORKING, and it waits for the manager, not the user.
func routedStop(it board.Item) bool {
	return it.Status == "stopped" && it.Route != ""
}

// joinWho is the "<seat>[ <actor>] <agent>/<model>" of a task's "└" row: from
// the team member that carries the task, else from the task's own run.
func joinWho(s board.Snapshot, it board.Item) (string, bool) {
	for _, m := range s.Team {
		if m.Task != it.ID {
			continue
		}
		var fields []string
		if seat := sanitize(m.Seat); seat != "" {
			fields = append(fields, seat)
		}
		if actor := sanitize(m.Actor); actor != "" {
			fields = append(fields, actor)
		}
		if who := agentModel(m.Agent, m.Model); who != "" {
			fields = append(fields, who)
		}
		if len(fields) > 0 {
			return strings.Join(fields, " "), true
		}
	}
	if run := sanitize(it.Run); run != "" {
		return strings.ReplaceAll(run, " / ", "/"), true
	}
	return "", false
}

// agentModel is "<agent>/<model>", or the one that is set.
func agentModel(agent, model string) string {
	agent, model = sanitize(agent), sanitize(model)
	switch {
	case agent == "":
		return model
	case model == "":
		return agent
	}
	return agent + "/" + model
}

// stageNow is what a task's "└" row says about its stage: a running write is
// "writing", another running stage "<stage> running", a failed one "<stage>
// failed", and a stage that has not started "waits for <stage>".
func stageNow(st board.Stage) string {
	switch st.State {
	case board.StateActive:
		if st.Name == "write" {
			return "writing"
		}
		return st.Name + " running"
	case board.StateFailed:
		return st.Name + " failed"
	}
	return "waits for " + st.Name
}

func joinIndent(n int) string { return strings.Repeat(" ", max(n, 0)) }

func gutterText(n int) string { return strings.Repeat(" ", max(n, 0)) }

// padCells is s padded with spaces to n cells.
func padCells(s string, n int) string {
	if w := Cells(s); w < n {
		return s + strings.Repeat(" ", n-w)
	}
	return s
}

// padLeft is s right-aligned in n cells.
func padLeft(s string, n int) string {
	if w := Cells(s); w < n {
		return strings.Repeat(" ", n-w) + s
	}
	return s
}

// centerCell is the one-cell text s of width in the middle cell of a column of
// width cells: cell (width-1)/2.
func centerCell(s string, width int) string {
	at := (width - 1) / 2
	if w := Cells(s); w > width {
		return cutCells(s, width)
	}
	return strings.Repeat(" ", at) + s + strings.Repeat(" ", max(width-at-Cells(s), 0))
}

// cutCellsEll is s cut to n cells, with "…" as the last cell when it does not
// fit.
func cutCellsEll(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if Cells(s) <= n {
		return s
	}
	return cutCells(s, n-1) + "…"
}

// trimParts drops the spaces at the end of a row.
func trimParts(parts []part) []part {
	for len(parts) > 0 {
		last := parts[len(parts)-1]
		last.text = strings.TrimRight(last.text, " ")
		if last.text != "" {
			parts[len(parts)-1] = last
			return parts
		}
		parts = parts[:len(parts)-1]
	}
	return parts
}

// dimParts is parts with every piece dim, for an idle board.
func dimParts(parts []part) []part {
	out := make([]part, len(parts))
	for i, p := range parts {
		out[i] = part{p.text, dim}
	}
	return out
}
