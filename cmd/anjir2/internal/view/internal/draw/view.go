package draw

import (
	"slices"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"

	"github.com/mfh7/anjir/v2/internal/board"
)

// View is what the board shows of its snapshot: the selected task and the first
// body row on screen. The live loop owns one View and changes it only on the
// loop's goroutine.
type View struct {
	// Selected is the id of the selected task; "" means none yet.
	Selected string
	// Top is the index of the first body row shown.
	Top int
	// Pane is the pane the frame is drawn in ("w8:p1"), or "" when the board
	// runs outside herdr. The wide footer names it.
	Pane string
	// Mode is the list of tasks or the detail of the open task.
	Mode Mode
	// Open is the id of the task the detail view shows; "" in the list.
	Open string
	// DetailTop is the index of the first text line the detail view shows.
	DetailTop int
	// compact is the layout of the frame the view is placed in: a compact
	// frame has no ledger line and drops its "└" rows first.
	compact bool
	// width is the width of the frame the view is placed in: the body is
	// built at it, so its rows are the ones the frame draws.
	width int
	// CanDetail is whether Enter can open a detail: a DetailFunc is set.
	CanDetail bool
	// detailLines is the number of wrapped lines of the open task's text at the
	// width of the frame. The live loop keeps it current; the text itself is
	// not in the view.
	detailLines int
	// HistSel is the index of the selected landing in the history view, and
	// HistTop the index of the first landing it shows.
	HistSel, HistTop int
	// fromHistory is whether the open detail was opened from the history, so
	// going back returns there.
	fromHistory bool
	// moved is whether a key moved the selection since it was last picked by
	// default: until then the first task does not pull Top, so a short frame
	// shows its body from the top, the needs-you box first.
	moved bool
	// scrolled is whether a key last scrolled the body instead of moving the
	// selection: Top then stays where the key put it.
	scrolled bool
	// Blink is the off phase of the watchdog's blinking dot: the live loop
	// flips it every 500 ms while the watchdog is on time, and the frame then
	// draws "○" for the green "●". --once leaves it false.
	Blink bool
}

// Place sets the layout of v for a frame of width columns and height rows of s,
// then settles the selection and Top for that frame. The live loop calls it
// before it applies a key or draws.
func (v View) Place(s board.Snapshot, width, height int) View {
	v.compact = isCompact(height)
	v.width = width
	return v.settle(s, width, BodyRoom(s, width, height))
}

// Apply changes v by one key and reports whether the key quits. In the list,
// bodyRows is the body room of the frame (BodyRoom): Up and Down move the
// selection by one task; PageUp and PageDown move by bodyRows-1 tasks, at least
// one; Home and End select the first and the last. Past the first or the last
// task the arrows and the page keys scroll the body (see scroll).
// Enter opens the detail of the selected task when a DetailFunc is set (see
// the detail view in detail.go); h opens the history (history.go); q and
// Ctrl-C quit, and Esc does nothing in the list. In the history bodyRows is its
// room (HistoryRoom). In the detail view bodyRows is the text room of the frame (DetailRoom),
// and the keys scroll or go back (see applyDetail). A list result is settled for
// s: see settle.
func (v View) Apply(k term.Key, s board.Snapshot, bodyRows int) (View, bool) {
	if v.Mode == ModeDetail {
		return v.applyDetail(k, bodyRows)
	}
	if v.Mode == ModeHistory {
		return v.applyHistory(k, s, bodyRows)
	}
	if k == term.KeyQuit || k == term.KeyQ {
		return v, true
	}
	if k == term.KeyH {
		v.Mode, v.HistSel, v.HistTop = ModeHistory, 0, 0
		return v, false
	}
	ids := selectable(s, v.compact, bodyRows)
	if top, ok := v.scroll(k, s, ids, bodyRows); ok {
		v.Top, v.scrolled = top, true
		return v.settle(s, v.width, bodyRows), false
	}
	if len(ids) > 0 {
		// A selection that is no longer shown counts as the first task, the one
		// the frame marks.
		cur := max(slices.Index(ids, v.Selected), 0)
		step := max(bodyRows-1, 1)
		switch k {
		case term.KeyUp:
			cur = max(cur-1, 0)
		case term.KeyDown:
			cur = min(cur+1, len(ids)-1)
		case term.KeyPageUp:
			cur = max(cur-step, 0)
		case term.KeyPageDown:
			cur = min(cur+step, len(ids)-1)
		case term.KeyHome:
			cur = 0
		case term.KeyEnd:
			cur = len(ids) - 1
		}
		switch k {
		case term.KeyUp, term.KeyDown, term.KeyPageUp, term.KeyPageDown, term.KeyHome, term.KeyEnd:
			v.moved, v.scrolled = true, false
		}
		v.Selected = ids[cur]
		if k == term.KeyEnter && v.CanDetail {
			v = v.openDetail(ids[cur])
		}
	}
	return v.settle(s, v.width, bodyRows), false
}

// scroll is the Top that key k gives when it scrolls the body of s instead of
// moving the selection, and whether it does. Up and PageUp scroll at the first
// task, Down and PageDown at the last one, by one row or a page; once scrolled,
// they also scroll back to the selected task. With no task they always scroll.
// Up on a fresh view stays at the top.
func (v View) scroll(k term.Key, s board.Snapshot, ids []string, room int) (int, bool) {
	body := bodyLines(s, v.width, time.Time{}, v.compact, "", room)
	cur := max(slices.Index(ids, v.Selected), 0)
	first, last := 0, len(body)-1
	if len(ids) > 0 {
		first, last = itemSpan(body, ids[cur])
	}
	step := 1
	if k == term.KeyPageUp || k == term.KeyPageDown {
		step = max(room-1, 1)
	}
	up, down := k == term.KeyUp || k == term.KeyPageUp, k == term.KeyDown || k == term.KeyPageDown
	top := v.Top
	if up && (cur == 0 || v.scrolled && first < top) {
		top -= step
	} else if down && (cur >= len(ids)-1 || v.scrolled && last >= top+room) {
		top += step
	} else {
		return top, false
	}
	top = clampTop(top, len(body), room)
	return top, v.scrolled || top != v.Top || up && !v.moved
}

// settle makes v valid for s with room body rows in a frame of width columns. A
// selected task that is still shown keeps its place by id; otherwise the first
// task is selected, or none when there is no task. Then Top moves as little as
// it can to keep the selected task's rows, its title, stage and reason rows,
// inside the room, and the rows of the box that belong to no task go with the
// first and the last task; when the room cannot hold both, the task's rows
// win. Top stays within the body.
func (v View) settle(s board.Snapshot, width, room int) View {
	ids := selectable(s, v.compact, room)
	if (v.Selected != "" || len(ids) > 0) && !slices.Contains(ids, v.Selected) {
		// A selection that left the board ends the user's moves: the view is
		// fresh again, from the top.
		v.Selected, v.moved, v.scrolled, v.Top = "", false, false, 0
		if len(ids) > 0 {
			v.Selected = ids[0]
		}
	}
	// The body here is built at the frame's width, so it holds the rows the
	// frame draws, the grid header included. RenderView settles Top again
	// against the body it draws, which is the same body.
	body := bodyLines(s, width, time.Time{}, v.compact, "", room)
	v.Top = keepTop(body, room, v.follow(ids, v.Selected), v.Top)
	return v
}

// follow is the task whose rows Top keeps in view: the selection, except after
// a key scrolled the body, and except the first task while no key has moved the
// selection (moved false). Those follow nothing, so the frame keeps Top where
// it is, at the top of a fresh view.
func (v View) follow(ids []string, sel string) string {
	if v.scrolled || !v.moved && len(ids) > 0 && sel == ids[0] {
		return ""
	}
	return sel
}

// keepTop moves top as little as it can so the rows of the selected task sel
// ("": none) sit within budget rows of body, and top stays within the body.
// The rows of a box that belong to no task, its top border with the title and
// its bottom border, go with the first and the last task: keepTop shows them
// too when the room has space for them, and the task's own rows win when it
// has not.
func keepTop(body []row, budget int, sel string, top int) int {
	top = clampTop(top, len(body), budget)
	if first, last := itemSpan(body, sel); first >= 0 && budget > 0 {
		boxFirst, boxLast := boxSpan(body, first, last)
		top = spanInView(top, budget, boxFirst, boxLast)
		top = spanInView(top, budget, first, last)
	}
	return clampTop(top, len(body), budget)
}

// spanInView moves top as little as it can so the rows first..last sit within
// budget rows of the body.
func spanInView(top, budget, first, last int) int {
	if last >= top+budget {
		top = last - budget + 1
	}
	if first < top {
		top = first
	}
	return top
}

// boxSpan is the span first..last widened over the box rows next to it that
// belong to no task: up over the rows above the box's first task, down over
// the rows below its last task.
func boxSpan(body []row, first, last int) (int, int) {
	for first > 0 && boxRowWithNoTask(body[first-1]) {
		first--
	}
	for last+1 < len(body) && boxRowWithNoTask(body[last+1]) {
		last++
	}
	return first, last
}

// boxRowWithNoTask reports whether r is a row of a box that belongs to no
// task: a border, the tickets box's header row, its blank row or its legend.
func boxRowWithNoTask(r row) bool { return r.full && r.id == "" }

// clampTop is top kept within a body of n rows shown in room rows: from 0 to
// n-room, and 0 when the body fits.
func clampTop(top, n, room int) int {
	return min(max(top, 0), max(n-room, 0))
}

// selectable is the ids of the tasks that have a grid or by-name row in the
// frame, in display order: NEEDS YOU first, then WORKING, or the last finished
// tasks on an idle board. The ids of the landed line have no row, so they are
// not selectable.
func selectable(s board.Snapshot, compact bool, room int) []string {
	tasks, _ := taskItems(s)
	ids := make([]string, 0, len(tasks))
	for _, it := range tasks {
		ids = append(ids, it.ID)
	}
	return ids
}

// itemSpan is the index of the first and the last row of task id in body, or
// -1 and -1 when body has none.
func itemSpan(body []row, id string) (int, int) {
	first, last := -1, -1
	if id == "" {
		return first, last
	}
	for i, r := range body {
		if r.id == id {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	return first, last
}
