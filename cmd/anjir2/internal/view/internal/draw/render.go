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
// is a list of keep sections: the needs-you box of everything that waits for the
// user, the heads-up box of everything to watch, then the open tasks as the
// tickets box, which a pane wide enough for its columns draws and a narrower one
// replaces with the narrow ticket card box, then the seats box and the providers
// box as one pair at the pane's last cell, then, under a blank row, the landed
// box of the newest landings. An idle wide frame with nothing to ask and nothing
// to watch draws the now box where the tickets box would stand. Only an idle
// wide frame below the box's boundary keeps today's grid or by-name rows, with
// the needs-you box and the heads-up box above them. A frame too short for its
// body gives up the gaps first, then the landed rows from the bottom, then the
// providers box and the seats box, and then the detail rows of the lowest task
// ids; no needs row and no heads-up row is a detail row, so none is dropped.
//
// A narrow frame (width 60 or less) draws the two-line header, the narrow count
// strip, a blank line in the full layout, its body and the narrow footer. It
// draws no seat strip, no landed line, no ledger line and no watchdog line. A
// non-idle narrow frame draws its open tasks as the narrow ticket card box,
// fitted to the room like a wide frame's body, and under them the seats box and
// the providers box stacked, one blank row above the seats box, and right under
// them the landed box; a short frame gives up the landed rows first, then the
// providers box, then the seats box, and all of them before any detail row.
// An idle narrow frame with nothing to ask and nothing to watch draws the now
// box, wrapped to the pane, and the same three boxes under it. Only an idle
// narrow frame with something waiting keeps the by-name or grid rows with their
// "└" rows: the last finished tasks, one row per task with its current stage by
// name, fitted with fitCompact. It draws neither the seats box, the providers
// box nor the landed box. No layout draws a group heading or a single-letter
// stage column.
func Render(s board.Snapshot, width, height int, now time.Time, color bool) string {
	return RenderView(s, View{}, width, height, now, color)
}

// RenderView draws one frame of the board as the view v shows it, with the same
// size rules as Render. The head rows, the strip and the bottom line are fixed;
// the body fills the rows between them, from v.Top on: the needs-you box, then
// the heads-up box, then the tasks, then the seat waits, then the seats box and
// the providers box, then the landed box. A wide frame fits its body to the
// room with fitSections at every height, and so does a narrow frame other than
// an idle one with something waiting, which fits its body with fitCompact. The
// head rows are the
// wide header of a wide frame and the two-line header of a narrow one, plus the
// read error and the empty-board message. The strip is the count strip at every
// width, in its wide form and in its narrow one. A full frame of either layout
// adds the blank line under the strip; that blank line and the strip are the
// only fixed rows a narrow frame draws under its head. The bottom line is the
// narrow footer in a narrow frame and the key-hint footer in a wide one, which
// names v.Pane and the frame's size.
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

	// The bottom line is one row at every width: the narrow footer in a narrow
	// frame, the key-hint footer in a wide one.
	limit := max(height-1, 0)
	head := headRows(s, width, now)
	if v.Blink {
		blinkHeart(head)
	}
	// The head rows take the top of the frame in this order: header line 1, the
	// read error, the empty-board message. A narrow frame's header line 2 is
	// reserved after the strip and gives up before it (Q11 a); the read error
	// keeps the rank it has in a wide frame.
	kept := make([]bool, len(head))
	left := limit
	for i := range head {
		if !wide && i == 1 {
			continue // header line 2
		}
		if left < 1 {
			break
		}
		kept[i] = true
		left--
	}
	strip := narrowStripParts(s, cw)
	if wide {
		strip = countStrip(s, cw)
	}
	useStrip := len(strip) > 0 && left > 0
	if useStrip {
		left--
	}
	if !wide && len(head) > 1 && left > 0 {
		kept[1] = true
		left--
	}
	// The blank line under the strip is the last fixed row to be reserved, so
	// a short pane gives it up first.
	useBlank := full && left > 0

	// The rows are drawn in the frame's own order: header line 1, header line
	// 2, the read error, the empty-board message, the strip, the blank line,
	// the body, the bottom line.
	var rows []row
	headLine := -1
	for i, r := range head {
		if !kept[i] {
			continue
		}
		if i == 0 {
			headLine = len(rows)
		}
		rows = append(rows, r)
	}
	if useStrip {
		rows = append(rows, row{parts: strip})
	}
	if useBlank {
		rows = append(rows, row{})
	}
	rows = append(rows, shown...)
	if wide {
		rows = append(rows, row{parts: footerParts(v, width, height)})
	} else {
		rows = append(rows, row{parts: narrowFooterParts(width, height)})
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
		// The header line is drawn to the pane's last cell at every width;
		// every other row keeps one cell short (D-59), but a row of the tickets
		// box fills the pane too.
		lineWidth := cw
		if i == headLine || r.full {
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

// headRows are the fixed rows at the top of a frame: the header rows, the read
// error and the empty-ledger message. width is the pane's width: a wide pane
// gets the one-line wide header, a narrow one the two-line narrow header.
func headRows(s board.Snapshot, width int, now time.Time) []row {
	var head []row
	if width >= wideWidth {
		head = []row{{parts: headerPartsWide(s, width, now)}}
	} else {
		head = narrowHeaderRows(s, width, now)
	}
	if s.Err != "" {
		head = append(head, row{parts: []part{{"error: " + s.Err, red}}})
	}
	if s.Empty {
		head = append(head, row{parts: []part{{"no anjir2 tasks yet in " + s.Repo, dim}}})
	}
	return head
}

// BodyRoom is the number of rows the body has in a frame of width columns and
// height rows of s: the height less the footer, the head rows, the count strip
// and, in the full layout, the blank line under the strip, never below 0. The
// rule is the same at every width, so a narrow frame's room no longer depends on
// the team, the landed tasks or the watchdog line. The view scrolls the body
// within this room.
func BodyRoom(s board.Snapshot, width, height int) int {
	h := normHeight(height)
	n := max(h-1-len(headRows(s, width, time.Time{})), 0) // the footer
	n = max(n-1, 0)                                       // the count strip
	if !isCompact(h) {
		n = max(n-1, 0) // the blank under the strip
	}
	return n
}

// bodyLines is the body of a frame as rows: the needs-you box, the heads-up box
// and the tasks. A wide body and a non-idle narrow one are a list of keep
// sections, the tickets box or the narrower card box among them, fitted to room
// rows with fitSections at every height, dropping the detail rows of the lowest
// task ids first, and never a needs or heads-up row; so is a quiet idle narrow
// body (quietIdle). Any other idle narrow body is the needs-you box, the
// heads-up box and the by-name or grid rows with their "└" rows, fitted with
// fitCompact. The row count of a narrow full body is near width-independent:
// only the grid header comes and goes, and RenderView settles Top against the
// rows it actually draws, so the view can place the selection before anything
// is drawn.
func bodyLines(s board.Snapshot, width int, now time.Time, compact bool, sel string, room int) []row {
	if _, idle := taskItems(s); width >= wideWidth || !idle || quietIdle(s, width, now) {
		return fitSections(frameSections(s, width, now, compact, sel), room)
	}
	body := frameBody(s, width, now, compact, sel)
	if compact {
		body = fitCompact(body, room)
	}
	return body
}

// frameBody is the body of an idle narrow frame that is not quiet (quietIdle)
// between the fixed rows: the
// hold line and the stale marker, the needs-you box, the heads-up box and the
// last finished tasks with their "└" rows. The needs and heads-up rows span the
// pane, so they are drawn at the pane's width, one cell wider than the rows under
// them. No blank row stands between the two boxes, as the ticket box follows the
// heads-up box without one in this body.
func frameBody(s board.Snapshot, width int, now time.Time, compact bool, sel string) []row {
	needs := needsBox(s, width, now)
	for i := range needs {
		needs[i].full = true
	}
	heads := headsUpBox(s, width)
	for i := range heads {
		heads[i].full = true
	}
	width = LineWidth(width) // one cell less than the pane
	tasks, idle := taskItems(s)
	var body []row
	body = append(body, idleHeldRows(s)...)
	if len(tasks) > 0 && !compact {
		body = append(body, staleMarker(s, tasks)...)
	}
	body = append(body, needs...)
	body = append(body, heads...)
	if len(tasks) > 0 {
		body = append(body, taskRows(s, tasks, width, now, compact, idle, sel)...)
	}
	body = append(body, needsWaits(s)...)
	return body
}

// frameSections is the body of every wide frame and of every narrow one but an
// idle one that is not quiet: the sections of bodySections, then the seats box
// and the providers box that sideSections lays out. Every side row is marked
// full, as the needs-you, heads-up and tickets box rows are, because boxPair and
// the stacked box lay a row out to exactly the pane's width (render_box.go) and
// the cut would take its last cell otherwise. A narrow frame gets the two boxes
// stacked from sideSections. The landed box is the last section (stepLanded), so the fit
// gives up its rows first: under a blank row in a wide frame or when no side box
// stands above it, right under the providers box in a narrow one, as the
// approved frames draw it. An idle narrow frame that is not quiet never comes
// here, because bodyLines draws its body with frameBody, so it draws none of the
// three boxes.
func frameSections(s board.Snapshot, width int, now time.Time, compact bool, sel string) []section {
	secs := bodySections(s, width, now, compact, sel)
	sides := sideSections(s, width, now)
	for _, sec := range sides {
		for i := range sec.rows {
			sec.rows[i].full = true
		}
		secs = append(secs, sec)
	}
	if box := landedBox(s, width, now); box != nil {
		for i := range box {
			box[i].full = true
		}
		secs = append(secs, section{rows: box, step: stepLanded, gap: width >= wideWidth || len(sides) == 0})
	}
	return secs
}

// bodySections is the body of every frame that frameSections draws, as keep
// sections, in the order the frame draws them: the hold line and the stale
// marker, the needs-you box, the heads-up box, the tickets box, the seat waits.
// The box spans the pane's width and says itself whether the pane is wide enough
// for its columns (Q1 (e)); a pane below that draws the narrow ticket card box
// instead (D-716), which holds every task's card and detail rows and no grid or
// by-name row. An idle board draws no ticket box (Q4 a). A quiet one
// (quietIdle) draws only the now box after the hold line, in a narrow pane and
// where the box would stand; an idle board with something waiting draws no last
// finished task there, only its needs-you box, heads-up box and seat waits.
// Between the narrow width and the box's boundary it keeps today's grid or
// by-name rows. The needs-you box and the heads-up box come before that choice
// at every width, so an idle board's open decisions and seat odd rows are drawn
// too. Both boxes give up a detail row before any other row, the lowest task id
// first, and never a task's own row, its track or a border (n-fit); no needs
// row and no heads-up row is a detail row, so the fit never drops one and gives
// up the gap above and below them first.
func bodySections(s board.Snapshot, width int, now time.Time, compact bool, sel string) []section {
	head := idleHeldRows(s)
	tasks, idle := taskItems(s)
	if len(tasks) > 0 && !compact {
		head = append(head, staleMarker(s, tasks)...)
	}
	if quietIdle(s, width, now) {
		quiet := nowBox(s, width, now)
		for i := range quiet {
			quiet[i].full = true
		}
		return []section{{rows: head, step: stepKeep}, {rows: quiet, step: stepKeep, gap: true}}
	}
	// The needs-you box is its own section right after the head, empty when
	// nothing waits for the user.
	needs := needsBox(s, width, now)
	for i := range needs {
		needs[i].full = true
	}
	var needsSec []section
	if len(needs) > 0 {
		needsSec = []section{{rows: needs, step: stepKeep, gap: true}}
	}
	// The heads-up box follows it, and only when there is something to watch.
	heads := headsUpBox(s, width)
	for i := range heads {
		heads[i].full = true
	}
	var headsSec []section
	if len(heads) > 0 {
		headsSec = []section{{rows: heads, step: stepKeep, gap: true}}
	}
	// The box is the body's third section, and its nil is the whole decision:
	// below the boundary the frame draws the card box, or today's body when the
	// board is idle.
	if box := ticketsBox(s, tasks, width, now, compact); box != nil {
		if idle {
			secs := []section{{rows: head, step: stepKeep}}
			secs = append(secs, needsSec...)
			secs = append(secs, headsSec...)
			return append(secs, section{rows: needsWaits(s), step: stepKeep, gap: true})
		}
		for i := range box {
			box[i].full = true
			box[i].selected = box[i].title && box[i].id == sel
		}
		secs := []section{{rows: head, step: stepKeep}}
		secs = append(secs, needsSec...)
		secs = append(secs, headsSec...)
		secs = append(secs, section{rows: box, step: stepKeep, gap: true})
		return append(secs, section{rows: needsWaits(s), step: stepKeep, gap: true})
	}
	// A pane too narrow for the box's columns draws the narrow ticket card
	// instead (D-716), in a compact and a full frame alike. An idle board
	// keeps today's body.
	if !idle {
		cards := cardsBox(s, tasks, width, now)
		for i := range cards {
			cards[i].full = true
			cards[i].selected = cards[i].title && cards[i].id == sel
		}
		secs := []section{{rows: head, step: stepKeep}}
		secs = append(secs, needsSec...)
		secs = append(secs, headsSec...)
		secs = append(secs, section{rows: cards, step: stepKeep, gap: true})
		return append(secs, section{rows: needsWaits(s), step: stepKeep, gap: true})
	}
	var rest []row
	if len(tasks) > 0 {
		rest = append(rest, taskRows(s, tasks, LineWidth(width), now, compact, idle, sel)...)
	}
	rest = append(rest, needsWaits(s)...)
	// Without a needs item or a heads-up row an idle board keeps its one
	// section, so the blank either box brings never appears on a frame with
	// nothing to ask and nothing to watch.
	if len(needs) == 0 && len(heads) == 0 {
		return []section{{rows: slices.Concat(head, rest), step: stepKeep}}
	}
	secs := []section{{rows: head, step: stepKeep}}
	secs = append(secs, needsSec...)
	secs = append(secs, headsSec...)
	return append(secs, section{rows: rest, step: stepKeep, gap: true})
}

// quietIdle says whether a frame draws the now box: the board has no open task,
// nothing waits for the user (no needs row, no heads-up row, no seat wait), and
// the pane is narrow or wide enough for the tickets box. An idle wide pane below
// the box keeps today's rows.
func quietIdle(s board.Snapshot, width int, now time.Time) bool {
	tasks, idle := taskItems(s)
	if !idle || len(needsBox(s, width, now)) > 0 || len(headsUpBox(s, width)) > 0 || len(needsWaits(s)) > 0 {
		return false
	}
	return width < wideWidth || ticketsBox(s, tasks, width, now, false) != nil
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
