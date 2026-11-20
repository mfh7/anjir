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
	// The full layout gives the feed its rows first, so the selection scrolls
	// within the same window the frame draws.
	budget := room
	body := bodyLines(s, 0, time.Time{}, v.compact, "", room)
	if !v.compact {
		budget = max(room-feedMinRows, 0)
		body = fitFull(body, budget, s)
	}
	v.Top = clampTop(v.Top, len(body), budget)
	if first, last := itemSpan(body, v.Selected); first >= 0 && budget > 0 {
		if last >= v.Top+budget {
			v.Top = last - budget + 1
		}
		if first < v.Top {
			v.Top = first
		}
	}
	v.Top = clampTop(v.Top, len(body), budget)
	return v
}

// clampTop is top kept within a body of n rows shown in room rows: from 0 to
// n-room, and 0 when the body fits.
func clampTop(top, n, room int) int {
	return min(max(top, 0), max(n-room, 0))
}

// selectable is the ids of the tasks that have their own row in the frame, in
// display order. The compact layout shows no CLOSED task, and its DONE summary
// is one row for the whole group, so neither has selectable rows. In the full
// layout the body is shortened to leave the feed its room; a task behind
// "+N more" has no row and is not selectable.
func selectable(s board.Snapshot, compact bool, room int) []string {
	var ids []string
	flow := flowLast(s, compact)
	for _, it := range flow {
		ids = append(ids, it.ID)
	}
	for _, g := range s.Groups {
		if compact && (g.Name == board.GroupDone || g.Name == board.GroupClosed) {
			continue
		}
		for _, it := range withoutIDs(displayItems(g), flow) {
			ids = append(ids, it.ID)
		}
	}
	if compact || room < 1 {
		return ids
	}
	body := fitFull(bodyLines(s, 0, time.Time{}, false, "", room), max(room-feedMinRows, 0), s)
	shown := make(map[string]bool, len(body))
	for _, r := range body {
		if r.title {
			shown[r.id] = true
		}
	}
	return slices.DeleteFunc(ids, func(id string) bool { return !shown[id] })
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
