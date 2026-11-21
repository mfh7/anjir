package draw

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// part is a piece of a line and the ANSI style it gets when colors are on.
type part struct{ text, sgr string }

// row is one line of the frame. drop says whether a compact frame may remove
// the row when it does not fit; id is the task a row belongs to (its main row
// and its "└" row), and orders the "└" rows, oldest first. title marks the
// task's own row, the one that is selected. heading marks a section heading
// (TEAM, ACTIVITY): it is kept only when a row is drawn under it. A row with no
// parts is a blank line. selected marks the row of the selected task.
type row struct {
	parts    []part
	drop     dropClass
	id       string
	heading  bool
	title    bool
	selected bool
}

// dropClass is the order in which a compact frame gives up rows.
type dropClass int

const (
	dropNone dropClass = iota
	dropDoneRow
	dropJoinRow
)

const (
	reset  = "\x1b[0m"
	bold   = "\x1b[1m"
	dim    = "\x1b[2m"
	red    = "\x1b[31m"
	green  = "\x1b[32m"
	yellow = "\x1b[33m"
	cyan   = "\x1b[36m"
	// reverseSGR is the style of a selected row when colors are on.
	reverseSGR = "\x1b[7m"
)

const (
	// compactHeight is the largest height of the compact layout. The board's
	// own pane has a floor of 23 rows, but a user may still shrink it, so the
	// compact layout remains the fallback.
	compactHeight = 16
	// narrowWidth is the width below which title and team rows drop their
	// optional columns.
	narrowWidth = 60
	// markWidth is the gutter before the title rows when a task is selected:
	// ">" or a space, then a space.
	markWidth = 2
	// feedMinRows is the room the activity feed needs: a blank line, its
	// heading and at least four entries.
	feedMinRows = 6
)

// groupSGR and kindSGR give the groups and the event kinds their colors.
var groupSGR = map[string]string{
	board.GroupNeeds: "\x1b[1;35m",
	board.GroupDone:  "\x1b[1;32m",
}

var kindSGR = map[string]string{
	"tier":     "\x1b[36m",
	"dispatch": "\x1b[34m",
	"report":   "\x1b[97m",
	"test":     "\x1b[33m",
	"verdict":  "\x1b[35m",
	"watchdog": "\x1b[95m",
	"merge":    "\x1b[32m",
	"escalate": "\x1b[1;31m",
	"stopped":  "\x1b[1;31m",
	"close":    "\x1b[1;36m",

	"api-block": "\x1b[1;31m",
	"api-clear": "\x1b[97m",
}

// Render draws one frame of the board, at most height lines of width-1 cells (a
// line never uses the pane's last column). now sets the elapsed times and the
// heartbeat age; color adds ANSI styles.
// Lines are cut by runes and sanitized, so a ledger line can never move the
// cursor or change the screen. A width or height below 1 means 80 or 24.
// Render is RenderView with a zero View: no task is selected.
//
// A frame of height 17 or more is the full layout. It shows the TEAM block,
// the open tasks as a grid or, when the pane is too narrow for it, one row per
// task with its current stage by name, both with a "└" row under each task;
// then DONE and CLOSED, and the activity feed, which always keeps feedMinRows
// rows; DONE and CLOSED are shortened first. A shorter frame is the compact
// layout: one team row, the by-name rows, one done row and the newest activity
// entries. No layout draws a group heading or a single-letter stage column.
func Render(s board.Snapshot, width, height int, now time.Time, color bool) string {
	return RenderView(s, View{}, width, height, now, color)
}

// RenderView draws one frame of the board as the view v shows it, with the same
// size rules as Render. The header and the watchdog line stay fixed; the body
// (the TEAM block, the tasks and the finished rows) fills the rows between
// them, from v.Top on. The selected task's row is marked with ">" in the first
// column, or with colors the whole row in reverse video. The other task rows,
// the grid header and the "└" rows get the same two-cell gutter, so the columns
// line up. A selection the frame does not show is not marked.
func RenderView(s board.Snapshot, v View, width, height int, now time.Time, color bool) string {
	if width < 1 {
		width = 80
	}
	height = normHeight(height)
	compact := isCompact(height)
	room := BodyRoom(s, height)
	sel := v.Selected
	if !slices.Contains(selectable(s, compact, room), sel) {
		sel = ""
	}
	// Layout is decided on the pane's width; every line is cut one cell
	// shorter, so none uses the last column.
	cw := LineWidth(width)
	body := bodyLines(s, width, now, compact, sel, room)
	// The full layout keeps feedMinRows rows for the feed: the body scrolls or
	// gives up DONE and CLOSED rows first, and the feed stays.
	budget := room
	if !compact {
		budget = max(room-feedMinRows, 0)
		body = fitFull(body, budget, s)
	}
	// The frame settles Top against the rows it actually draws, at its own
	// width, so the selected task is in view whatever layout Place settled
	// against.
	top := keepTop(body, budget, sel, v.Top)
	limit := max(height-len(statusRows(s.Watchdog)), 0)
	head := headRows(s, cw, now)

	shown := dropOrphans(body[top:min(top+budget, len(body))])
	rows := slices.Concat(head[:min(len(head), limit)], shown)
	// The rows left after the body take the feed: the compact layout shows the
	// newest entries without a heading, the full one a blank line and ACTIVITY.
	avail := limit - min(len(head), limit) - len(shown)
	if compact {
		rows = append(rows, compactActivity(s.Activity, avail, now)...)
	} else if avail >= feedMinRows {
		rows = append(rows, activityBlock(s.Activity, avail-2, now)...)
	}
	// The watchdog status line is the last line of the frame.
	rows = append(rows, statusRows(s.Watchdog)...)
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		parts := r.parts
		if r.selected && color {
			parts = reversed(parts, cw)
		}
		out = append(out, fit(parts, cw, color))
	}
	return strings.Join(out, "\n")
}

// normHeight is the height a frame is drawn at: a height below 1 means 24.
func normHeight(height int) int {
	if height < 1 {
		return 24
	}
	return height
}

// isCompact reports whether a frame of this height is the compact layout.
func isCompact(height int) bool {
	return normHeight(height) <= compactHeight
}

// headRows are the fixed rows at the top of a frame: the title line, the read
// error, and the empty-ledger message.
func headRows(s board.Snapshot, width int, now time.Time) []row {
	head := []row{{parts: headerParts(s, width, now)}}
	if s.Err != "" {
		head = append(head, row{parts: []part{{"error: " + s.Err, red}}})
	}
	if s.Empty {
		head = append(head, row{parts: []part{{"no anjir2 tasks yet in " + s.Repo, dim}}})
	}
	return head
}

// BodyRoom is the number of rows the body has in a frame of height rows of s:
// the frame less its header rows and its watchdog line. The view scrolls the
// body within this room.
func BodyRoom(s board.Snapshot, height int) int {
	budget := max(normHeight(height)-len(statusRows(s.Watchdog)), 0)
	return max(budget-len(headRows(s, 0, time.Time{})), 0)
}

// bodyLines is the body of a frame as rows: the TEAM section and the groups. A
// compact body is fitted to room rows, dropping rows in the order fitCompact
// gives. The row count of a full body is near width-independent: only the grid
// header comes and goes, and RenderView settles Top against the rows it
// actually draws, so the view can place the selection before anything is
// drawn.
func bodyLines(s board.Snapshot, width int, now time.Time, compact bool, sel string, room int) []row {
	body := frameBody(s, width, now, compact, sel)
	if compact {
		body = fitCompact(body, room)
	}
	return body
}

// frameBody is the part of the frame below the header: the team, the open
// tasks, and the finished tasks. The compact layout shows one team row, the
// by-name rows with their "└" rows, and a one-row summary of DONE; CLOSED is
// left out.
func frameBody(s board.Snapshot, width int, now time.Time, compact bool, sel string) []row {
	narrow := width < narrowWidth
	width = LineWidth(width) // one cell less than the pane
	var body []row
	if len(s.Team) > 0 {
		if compact {
			body = append(body, row{parts: teamLine(s.Team, width)})
		} else {
			body = append(body, row{parts: []part{{"TEAM", bold}}, heading: true})
			body = append(body, teamRows(s.Team, narrow)...)
		}
	}
	body = append(body, questionRows(s)...)
	tasks, idle := taskItems(s)
	if len(tasks) > 0 {
		if !compact {
			body = append(body, row{})
			body = append(body, staleMarker(s, tasks)...)
		}
		body = append(body, taskRows(s, tasks, width, now, compact, idle, sel)...)
	}
	body = append(body, needsWaits(s)...)
	if finished := finishedRows(s, width, now, compact, sel); len(finished) > 0 {
		if !compact {
			body = append(body, row{})
		}
		body = append(body, finished...)
	}
	return body
}

// staleMarker is the stale watchdog line drawn right above the first task row,
// when a task waits for the user: nobody watches the tasks that wait for the
// user then. It replaces the marker the NEEDS YOU heading carried.
func staleMarker(s board.Snapshot, tasks []board.Item) []row {
	if !s.Watchdog.Stale || !slices.ContainsFunc(tasks, waitsForYou) {
		return nil
	}
	return []row{{parts: []part{{s.Watchdog.Line, red}}}}
}

// needsWaits are the NEEDS YOU rows that belong to no task, such as a seat
// that waits for the user.
func needsWaits(s board.Snapshot) []row {
	var rows []row
	for _, g := range s.Groups {
		if g.Name != board.GroupNeeds {
			continue
		}
		for _, l := range g.Waits {
			rows = append(rows, waitRow(l))
		}
	}
	return rows
}

// finishedRows are the DONE and CLOSED tasks: each task's result row, without
// the group heading and its count. The compact layout shows DONE as one summary
// row and leaves CLOSED out. The tasks on the idle board's grid are not
// repeated here.
func finishedRows(s board.Snapshot, width int, now time.Time, compact bool, sel string) []row {
	titleWidth := width
	if sel != "" {
		titleWidth -= markWidth
	}
	var rows []row
	for _, g := range s.Groups {
		if g.Name != board.GroupDone && g.Name != board.GroupClosed {
			continue
		}
		items := withoutIDs(displayItems(g), s.FlowLast)
		if compact {
			if g.Name == board.GroupDone && len(items) > 0 {
				rows = append(rows, doneSummary(items, width))
			}
			continue
		}
		mark, sgr := "✓", green
		if g.Name == board.GroupClosed {
			mark, sgr = "-", cyan
		}
		for _, it := range items {
			rows = append(rows, itemRow(finishedRow(it, mark, sgr, titleWidth, now), it.ID, sel))
		}
	}
	return rows
}

// withoutIDs is items without those whose id is in drop.
func withoutIDs(items, drop []board.Item) []board.Item {
	if len(drop) == 0 {
		return items
	}
	var out []board.Item
	for _, it := range items {
		if !slices.ContainsFunc(drop, func(d board.Item) bool { return d.ID == it.ID }) {
			out = append(out, it)
		}
	}
	return out
}

// itemRow makes r the task's own row for id. With a selection (sel not empty)
// it gets the gutter: "> " for the selected task, else two spaces.
func itemRow(r row, id, sel string) row {
	r.id, r.title = id, true
	if sel != "" {
		gutter := "  "
		r.selected = id == sel
		if r.selected {
			gutter = "> "
		}
		r.parts = append([]part{{gutter, ""}}, r.parts...)
	}
	return r
}

// reversed is the parts of the selected row with colors on: every piece in
// reverse video, and the row padded with blanks to width, so the bar covers the
// whole row.
func reversed(parts []part, width int) []part {
	total := 0
	out := make([]part, 0, len(parts)+1)
	for _, p := range parts {
		total += Cells(sanitize(p.text))
		out = append(out, part{p.text, reverseSGR + p.sgr})
	}
	if pad := width - total; pad > 0 {
		out = append(out, part{strings.Repeat(" ", pad), reverseSGR})
	}
	return out
}

// dropOrphans removes the rows at the end of a cut frame that have nothing
// under them: a heading, or the blank line that comes before the feed. It
// stops at the first row that is neither, so a heading with rows below stays.
func dropOrphans(rows []row) []row {
	for len(rows) > 0 {
		last := rows[len(rows)-1]
		if !last.heading && len(last.parts) > 0 {
			break
		}
		rows = rows[:len(rows)-1]
	}
	return rows
}

// statusRows is the watchdog status line, or nothing when there is none.
func statusRows(w watchdogstate.Watchdog) []row {
	if w.Line == "" {
		return nil
	}
	sgr := dim
	if w.Stale {
		sgr = red
	}
	return []row{{parts: []part{{w.Line, sgr}}}}
}

// fitCompact removes rows from a compact frame until it fits the budget: the
// done row first, then the "└" rows of the oldest tasks. Every other row stays,
// and the caller cuts what is still too long.
func fitCompact(rows []row, budget int) []row {
	for len(rows) > budget {
		i := slices.IndexFunc(rows, func(r row) bool { return r.drop == dropDoneRow })
		if i < 0 {
			i = oldestJoin(rows)
		}
		if i < 0 {
			break
		}
		rows = slices.Delete(rows, i, i+1)
	}
	return rows
}

// oldestJoin is the index of the "└" row of the lowest task id, or -1.
func oldestJoin(rows []row) int {
	best := -1
	for i, r := range rows {
		if r.drop == dropJoinRow && (best < 0 || board.IDCmp(r.id, rows[best].id) < 0) {
			best = i
		}
	}
	return best
}

// elapsed is the task's age, or for a finished task its duration. Empty when
// the creation time is unknown.
func elapsed(it board.Item, now time.Time) string {
	if it.Created.IsZero() {
		return ""
	}
	end := now
	if !it.Finished.IsZero() {
		end = it.Finished
	}
	d := max(end.Sub(it.Created), 0)
	s := int(d / time.Second)
	if s < 3600 {
		return fmt.Sprintf("%dm%02ds", s/60, s%60)
	}
	return fmt.Sprintf("%dh%02dm", s/3600, s%3600/60)
}

// fit joins the parts of one line, cut to width display cells (the last word on
// the width: rows laid out by runes are cut here again by cells). A style is written
// around each piece after the cut, so no escape sequence is ever split.
func fit(parts []part, width int, color bool) string {
	var b strings.Builder
	left := width
	for _, p := range parts {
		text := cutCells(sanitize(p.text), left)
		if text == "" {
			continue
		}
		left -= Cells(text)
		if color && p.sgr != "" {
			b.WriteString(p.sgr + text + reset)
		} else {
			b.WriteString(text)
		}
	}
	return b.String()
}

// cutParts cuts a row to width runes and ends the cut with "…". Each piece
// keeps its own style.
func cutParts(parts []part, width int) []part {
	total := 0
	for _, p := range parts {
		total += runeLen(sanitize(p.text))
	}
	if total <= width {
		return parts
	}
	budget := max(width-1, 0)
	var out []part
	for _, p := range parts {
		if budget == 0 {
			break
		}
		text := cut(sanitize(p.text), budget)
		budget -= runeLen(text)
		out = append(out, part{text, p.sgr})
	}
	return append(out, part{"…", ""})
}

// cut keeps the first n runes of s. It never cuts inside a multi-byte
// character.
func cut(s string, n int) string {
	r := []rune(s)
	return string(r[:min(max(n, 0), len(r))])
}

// cutEll is cut with "…" when s does not fit: n runes in all, the last one
// the ellipsis.
func cutEll(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// sanitize turns control characters, including C1 controls, into spaces so
// that no text from the ledger can carry an escape sequence to the terminal.
// It maps one rune to one rune, so rune counts are unchanged.
func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }
