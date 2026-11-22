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
// ("Questions waiting for the user"): it is kept only when a row is drawn
// under it. A row with no parts is a blank line. selected marks the row of the
// selected task. full marks a row of the tickets box: it spans the whole pane
// and is cut at its last cell, not one cell short.
type row struct {
	parts    []part
	drop     dropClass
	id       string
	heading  bool
	title    bool
	selected bool
	full     bool
}

// dropClass is the order in which a compact frame gives up rows.
type dropClass int

const (
	dropNone dropClass = iota
	dropJoinRow
)

const (
	reset  = "\x1b[0m"
	bold   = "\x1b[1m"
	dim    = "\x1b[2m"
	red    = "\x1b[31m"
	green  = "\x1b[32m"
	yellow = "\x1b[33m"
	// reverseSGR is the style of a selected row when colors are on.
	reverseSGR = "\x1b[7m"
)

const (
	// compactHeight is the largest height of the compact layout. The board's
	// own pane has a floor of 23 rows, but a user may still shrink it, so the
	// compact layout remains the fallback.
	compactHeight = 16
	// narrowWidth is the width below which the detail rows drop their
	// optional columns.
	narrowWidth = 60
	// wideWidth is the narrowest pane that gets the wide frame: the approved
	// mockup's 110-column frame, shrunk. The approved narrow frame is 60 wide,
	// so the wide frame starts at the next cell.
	wideWidth = 61
	// markWidth is the gutter before the title rows when a task is selected:
	// ">" or a space, then a space.
	markWidth = 2
)

// groupSGR and kindSGR give the groups and the event kinds their colors.
var groupSGR = map[string]string{
	board.GroupNeeds: "\x1b[1;35m",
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

// Render draws one frame of the board, at most height lines: the wide header
// fills the pane's last cell and every other line is cut one cell short. now
// sets the elapsed times and the heartbeat age; color adds ANSI styles.
// Lines are cut by cells and sanitized, so a ledger line can never move the
// cursor or change the screen. A width or height below 1 means 80 or 24.
// Render is RenderView with a zero View: no task is selected.
//
// A wide frame (width 61 or more) draws the wide header, the head rows, the
// count strip, a blank line in the full layout, its body fitted to the room,
// and the key-hint footer. It draws no landed line and no ledger line. Its body
// is a list of keep sections; the open tasks are the tickets box, which a pane
// wide enough for its columns draws and a narrower one replaces with the narrow
// ticket card box. Only an idle wide frame below the box's boundary keeps
// today's grid or by-name rows. A frame too short for its body drops the detail
// rows of the lowest task ids first and keeps every task row. A narrow frame of
// height 17 or more is the full layout: the head rows, the seat strip, a blank
// line, the tasks as a grid or, when the pane is too narrow for it, one row per
// task with its current stage by name, each with its "└" row, then the landed
// line and the ledger line. A narrow frame below that is the compact layout:
// head rows, the seat strip, the by-name rows with their "└" rows and the
// landed line, then the watchdog line. No layout draws a group heading or a
// single-letter stage column.
func Render(s board.Snapshot, width, height int, now time.Time, color bool) string {
	return RenderView(s, View{}, width, height, now, color)
}

// RenderView draws one frame of the board as the view v shows it, with the same
// size rules as Render. The head rows, the strip and the bottom line are fixed;
// the body (the questions and the tasks) fills the rows between them, from
// v.Top on. A wide frame fits its body to the room with fitSections at every
// height; a narrow frame fits a compact body with fitCompact. The head rows are
// the wide header of a wide frame and the one-line header of a narrow one, plus
// the read error and the empty-board message. The strip is the count strip in a
// wide frame, which always draws it, and the seat strip in a narrow one, which
// needs a team. A narrow full frame adds the blank line under the strip, the
// blank line above the bottom lines, the landed line and the ledger line; a
// wide full frame adds only the blank line under the strip. The bottom line is
// the watchdog line in a narrow frame and the key-hint footer in a wide one,
// which names v.Pane and the frame's size.
// A pane of wideWidth cells or more draws the wide header and the rows of the
// tickets box, or of the narrower card box, at the pane's last cell, and every
// other row one cell short. The selected task is marked per layout: in either
// box with ">" after its glyph in a plain frame and with reverse video on the
// content between its borders with colors, else with ">" in the first column or
// with colors the whole row in reverse video, the other task rows, the grid
// header and the "└" rows taking the same two-cell gutter, so the columns line
// up. A selection the frame does not show is not marked.
func RenderView(s board.Snapshot, v View, width, height int, now time.Time, color bool) string {
	if width < 1 {
		width = 80
	}
	height = normHeight(height)
	compact := isCompact(height)
	full := !compact
	wide := width >= wideWidth
	room := BodyRoom(s, width, height)
	sel := v.Selected
	if !slices.Contains(selectable(s, compact, room), sel) {
		sel = ""
	}
	// Layout is decided on the pane's width; every line is cut one cell
	// shorter, so none uses the last column. A row of the tickets box spans the
	// pane and takes its last cell.
	cw := LineWidth(width)
	body := bodyLines(s, width, now, compact, sel, room)
	// The frame settles Top against the rows it actually draws, at its own
	// width, so the selected task is in view whatever layout Place settled
	// against.
	top := keepTop(body, room, sel, v.Top)
	shown := dropOrphans(body[top:min(top+room, len(body))])

	// The bottom line: the footer of a wide frame, else the watchdog line.
	bottom := len(statusRows(s.Watchdog))
	if wide {
		bottom = 1
	}
	limit := max(height-bottom, 0)
	head := headRows(s, width, now)
	headShown := min(len(head), limit)
	rows := head[:headShown]
	left := limit - len(rows)
	// The fixed rows below the head give up, from the end: the ledger line,
	// the blank above the bottom lines, the blank under the strip, the landed
	// line, the strip. They are reserved in the reverse order, the strip
	// first, so that at every height from three on the header is the first
	// line and the bottom line the last, and a scarce row goes to the row
	// that gives up last. A wide frame has only the strip and, in the full
	// layout, the blank under it: it draws no landed line and no ledger line.
	take := func(n int) bool {
		if left < n {
			return false
		}
		left -= n
		return true
	}
	strip := seatStrip(s.Team, cw)
	if wide {
		strip = countStrip(s, cw)
	}
	landed := landedRow(s, cw)
	useStrip := len(strip) > 0 && take(1)
	useLanded := !wide && len(landed) > 0 && take(1)
	useBlank1 := full && take(1)
	useBlank2 := !wide && full && len(shown) > 0 && take(1)
	useLedger := !wide && full && take(1)

	if useStrip {
		rows = append(rows, row{parts: strip})
	}
	if useBlank1 {
		rows = append(rows, row{})
	}
	rows = append(rows, shown...)
	if useBlank2 {
		rows = append(rows, row{})
	}
	if useLanded {
		rows = append(rows, landed...)
	}
	if useLedger {
		rows = append(rows, ledgerRow(s, cw, now)...)
	}
	// The bottom line is the last line of the frame.
	if wide {
		rows = append(rows, row{parts: footerParts(v, width, height)})
	} else {
		rows = append(rows, statusRows(s.Watchdog)...)
	}
	out := make([]string, 0, len(rows))
	for i, r := range rows {
		parts := r.parts
		if r.selected && color {
			if r.full {
				parts = reversedBox(parts)
			} else {
				parts = reversed(parts, cw)
			}
		} else if r.selected && r.full {
			parts = markBoxRow(parts)
		}
		// The wide header is drawn to the pane's last cell; every other row
		// keeps one cell short (D-59), but a row of the tickets box fills the
		// pane too.
		lineWidth := cw
		if wide && headShown > 0 && i == 0 || r.full {
			lineWidth = width
		}
		out = append(out, fit(parts, lineWidth, color))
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

// headRows are the fixed rows at the top of a frame: the header line, the read
// error, and the empty-ledger message. width is the pane's width: a wide pane
// gets the wide header, a narrow one the one-line header.
func headRows(s board.Snapshot, width int, now time.Time) []row {
	header := headerParts(s, LineWidth(width), now)
	if width >= wideWidth {
		header = headerPartsWide(s, width, now)
	}
	head := []row{{parts: header}}
	if s.Err != "" {
		head = append(head, row{parts: []part{{"error: " + s.Err, red}}})
	}
	if s.Empty {
		head = append(head, row{parts: []part{{"no anjir2 tasks yet in " + s.Repo, dim}}})
	}
	return head
}

// BodyRoom is the number of rows the body has in a frame of width columns and
// height rows of s. A wide frame keeps the footer, the head rows, the count
// strip and, in the full layout, the blank line under the strip. A narrow frame
// keeps its bottom line (the watchdog line, or nothing without one), its head
// rows, its seat strip when there is a team, its landed line when something
// landed, and, in the full layout, the two blank lines and the ledger line. The
// view scrolls the body within this room.
func BodyRoom(s board.Snapshot, width, height int) int {
	h := normHeight(height)
	if width >= wideWidth {
		n := max(h-1-len(headRows(s, width, time.Time{})), 0) // the footer
		n = max(n-1, 0)                                       // the count strip
		if !isCompact(h) {
			n = max(n-1, 0) // the blank under the strip
		}
		return n
	}
	bottom := len(statusRows(s.Watchdog))
	n := max(h-bottom, 0)
	n = max(n-len(headRows(s, width, time.Time{})), 0)
	if len(s.Team) > 0 {
		n = max(n-1, 0)
	}
	done, closed := landedIDs(s)
	if len(done)+len(closed) > 0 {
		n = max(n-1, 0)
	}
	if !isCompact(h) {
		n = max(n-3, 0)
	}
	return max(n, 0)
}

// bodyLines is the body of a frame as rows: the questions and the tasks. A wide
// body is a list of keep sections, the tickets box or the narrower card box
// among them, fitted to room rows with fitSections at every height, dropping
// the detail rows of the lowest task ids first. A narrow compact body is fitted
// with fitCompact. The row count of a narrow full body is near
// width-independent: only the grid header comes and goes, and RenderView
// settles Top against the rows it actually draws, so the view can place the
// selection before anything is drawn.
func bodyLines(s board.Snapshot, width int, now time.Time, compact bool, sel string, room int) []row {
	if width >= wideWidth {
		return fitSections(frameSections(s, width, now, compact, sel), room)
	}
	body := frameBody(s, width, now, compact, sel)
	if compact {
		body = fitCompact(body, room)
	}
	return body
}

// frameBody is the body of a narrow frame between the fixed rows: the questions,
// and the open tasks with their "└" rows.
func frameBody(s board.Snapshot, width int, now time.Time, compact bool, sel string) []row {
	width = LineWidth(width) // one cell less than the pane
	var body []row
	body = append(body, questionRows(s)...)
	tasks, idle := taskItems(s)
	if len(tasks) > 0 {
		if !compact {
			body = append(body, staleMarker(s, tasks)...)
		}
		body = append(body, taskRows(s, tasks, width, now, compact, idle, sel)...)
	}
	body = append(body, needsWaits(s)...)
	return body
}

// frameSections is the body of a wide frame as keep sections, in the order the
// frame draws them: the questions with the stale marker, the tickets box, the
// needs rows. The box spans the pane's width and says itself whether the pane
// is wide enough for its columns (Q1 (e)); a pane below that draws the narrow
// ticket card box instead (D-716), which holds every task's card and detail
// rows and no grid or by-name row. An idle board draws no box (Q4 a), and none
// of its last finished tasks either, at the widths where the box would stand:
// it keeps today's body, grid or by-name rows, until BL6 has the idle box.
// Both boxes give up a detail row before any other row, the lowest task id
// first, and never a task's own row, its track or a border (n-fit).
func frameSections(s board.Snapshot, width int, now time.Time, compact bool, sel string) []section {
	head := questionRows(s)
	tasks, idle := taskItems(s)
	if len(tasks) > 0 && !compact {
		head = append(head, staleMarker(s, tasks)...)
	}
	// The box is the body's second section, and its nil is the whole decision:
	// below the boundary the frame draws the card box, or today's body when the
	// board is idle.
	if box := ticketsBox(s, tasks, width, now, compact); box != nil {
		if idle {
			return []section{
				{rows: head, step: stepKeep},
				{rows: needsWaits(s), step: stepKeep, gap: true},
			}
		}
		for i := range box {
			box[i].full = true
			box[i].selected = box[i].title && box[i].id == sel
		}
		return []section{
			{rows: head, step: stepKeep},
			{rows: box, step: stepKeep, gap: true},
			{rows: needsWaits(s), step: stepKeep, gap: true},
		}
	}
	// A pane too narrow for the box's columns draws the narrow ticket card
	// instead (D-716), in a compact and a full frame alike. An idle board
	// keeps today's body until BL6.
	if !idle {
		cards := cardsBox(s, tasks, width, now)
		for i := range cards {
			cards[i].full = true
			cards[i].selected = cards[i].title && cards[i].id == sel
		}
		return []section{
			{rows: head, step: stepKeep},
			{rows: cards, step: stepKeep, gap: true},
			{rows: needsWaits(s), step: stepKeep, gap: true},
		}
	}
	body := head
	if len(tasks) > 0 {
		body = append(body, taskRows(s, tasks, LineWidth(width), now, compact, idle, sel)...)
	}
	body = append(body, needsWaits(s)...)
	return []section{{rows: body, step: stepKeep}}
}

// staleMarker is the stale watchdog line drawn right above the first task row,
// when a task waits for the user: nobody watches the tasks that wait for the
// user then. It is the first row of the body after any question rows.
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

// reversedBox is a selected row of the tickets box with colors on: the content
// between the borders in reverse video, the borders as they are. The row is
// already as wide as its box, so it needs no padding.
func reversedBox(parts []part) []part {
	out := slices.Clone(parts)
	for i := 1; i < len(out)-1; i++ {
		out[i].sgr = reverseSGR + out[i].sgr
	}
	return out
}

// markBoxRow is a selected row of the tickets box in a plain frame: the blank
// after the glyph becomes ">", so the box keeps its columns (Q5 b).
func markBoxRow(parts []part) []part {
	out := slices.Clone(parts)
	if len(out) < 2 || !strings.HasSuffix(out[1].text, " ") {
		return out
	}
	out[1].text = strings.TrimSuffix(out[1].text, " ") + ">"
	return out
}

// dropOrphans removes the rows at the end of a cut frame that have nothing
// under them: a heading, or a blank line. It stops at the first row that is
// neither, so a heading with rows below stays.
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

// fitCompact removes "└" rows from a compact frame, oldest task first, until
// it fits the budget. Every other row stays, and the caller cuts what is
// still too long.
func fitCompact(rows []row, budget int) []row {
	for len(rows) > budget {
		i := oldestJoin(rows)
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

// cut keeps the first n runes of s. It never cuts inside a multi-byte
// character.
func cut(s string, n int) string {
	r := []rune(s)
	return string(r[:min(max(n, 0), len(r))])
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
