package draw

import (
	"slices"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/term"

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
	// Mode is the list of tasks or the detail of the open task.
	Mode Mode
	// Open is the id of the task the detail view shows; "" in the list.
	Open string
	// DetailTop is the index of the first text line the detail view shows.
	DetailTop int
	// compact is the layout of the frame the view is placed in: a compact
	// frame shows no CLOSED task, and its DONE summary is not a task row.
	compact bool
	// CanDetail is whether Enter can open a detail: a DetailFunc is set.
	CanDetail bool
	// detailLines is the number of wrapped lines of the open task's text at the
	// width of the frame. The live loop keeps it current; the text itself is
	// not in the view.
	detailLines int
}

// Place sets the layout of v for a frame of height rows of s, then settles the
// selection and Top for that frame. The live loop calls it before it applies a
// key or draws.
func (v View) Place(s board.Snapshot, height int) View {
	v.compact = isCompact(height)
	return v.settle(s, BodyRoom(s, height))
}

// Apply changes v by one key and reports whether the key quits. In the list,
// bodyRows is the body room of the frame (BodyRoom): Up and Down move the
// selection by one task and stop at the ends; PageUp and PageDown move by
// bodyRows-1 tasks, at least one; Home and End select the first and the last.
// Enter opens the detail of the selected task when a DetailFunc is set (see
// the detail view in detail.go); Esc, q and Ctrl-C quit. In the detail view
// bodyRows is the text room of the frame (DetailRoom), and the keys scroll or
// go back (see applyDetail). A list result is settled for s: see settle.
func (v View) Apply(k term.Key, s board.Snapshot, bodyRows int) (View, bool) {
	if v.Mode == ModeDetail {
		return v.applyDetail(k, bodyRows)
	}
	if k == term.KeyQuit || k == term.KeyEsc || k == term.KeyQ {
		return v, true
	}
	ids := selectable(s, v.compact, bodyRows)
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
		v.Selected = ids[cur]
		if k == term.KeyEnter && v.CanDetail {
			v = v.openDetail(ids[cur])
		}
	}
	return v.settle(s, bodyRows), false
}

// settle makes v valid for s with room body rows. A selected task that is still
// shown keeps its place by id; otherwise the first task is selected, or none
// when there is no task. Then Top moves as little as it can to keep the
// selected task's rows, its title, stage and reason rows, inside the room, and
// Top stays within the body.
func (v View) settle(s board.Snapshot, room int) View {
	ids := selectable(s, v.compact, room)
	if !slices.Contains(ids, v.Selected) {
		v.Selected = ""
		if len(ids) > 0 {
			v.Selected = ids[0]
		}
	}
	// The layout here is decided without the frame's width, so its rows can
	// differ from the frame's by the grid header. RenderView settles Top again
	// against the body it actually draws, which is what the screen shows.
	budget := room
	body := bodyLines(s, 0, time.Time{}, v.compact, "", room)
	if !v.compact {
		budget = max(room-feedMinRows, 0)
		body = fitFull(body, budget, s)
	}
	v.Top = keepTop(body, budget, v.Selected, v.Top)
	return v
}

// keepTop moves top as little as it can so the rows of the selected task sel
// ("": none) sit within budget rows of body, and top stays within the body.
func keepTop(body []row, budget int, sel string, top int) int {
	top = clampTop(top, len(body), budget)
	if first, last := itemSpan(body, sel); first >= 0 && budget > 0 {
		if last >= top+budget {
			top = last - budget + 1
		}
		if first < top {
			top = first
		}
	}
	return clampTop(top, len(body), budget)
}

// clampTop is top kept within a body of n rows shown in room rows: from 0 to
// n-room, and 0 when the body fits.
func clampTop(top, n, room int) int {
	return min(max(top, 0), max(n-room, 0))
}

// selectable is the ids of the tasks that have a grid or by-name row in the
// frame, in display order: NEEDS YOU first, then WORKING, or the last finished
// tasks on an idle board. A finished task's row under DONE or CLOSED is not
// selectable, and the compact layout shows neither.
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
