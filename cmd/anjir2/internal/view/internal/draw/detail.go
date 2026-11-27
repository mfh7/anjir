package draw

import (
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/term"
)

// DetailFunc is the text of one task for the detail view: it takes the id of
// the task and returns the text the view shows. An error is shown in the view
// in place of the text. The board never knows how the text is made.
type DetailFunc func(id string) (string, error)

// Mode is what the board shows: the list of tasks, or the detail of one task.
type Mode int

const (
	// ModeList is the list of tasks.
	ModeList Mode = iota
	// ModeDetail is the detail of the open task.
	ModeDetail
	// ModeHistory is the list of every landing (history.go).
	ModeHistory
)

// detailChrome is the rows a detail frame keeps for its header and its status
// line; the text rows are the rest of the frame.
const detailChrome = 2

// DetailRoom is the number of text rows of a detail frame of height rows.
func DetailRoom(height int) int {
	return max(normHeight(height)-detailChrome, 0)
}

// openDetail switches v to the detail of task id, at its first line. The live
// loop then loads the text and sets its line count (WithText).
func (v View) openDetail(id string) View {
	v.Mode = ModeDetail
	v.Open = id
	v.DetailTop = 0
	v.detailLines = 0
	return v
}

// back switches v to the list, or to the history when the detail was opened
// from it. The selection and Top of the list and of the history are kept.
func (v View) back() View {
	v.Mode = ModeList
	if v.fromHistory {
		v.Mode = ModeHistory
	}
	v.fromHistory = false
	v.Open = ""
	v.DetailTop = 0
	v.detailLines = 0
	return v
}

// WithText records that the open text has lines wrapped lines in a text area
// of room rows, and keeps DetailTop within it: a longer text does not move the
// position, a shorter one clamps it.
func (v View) WithText(lines, room int) View {
	v.detailLines = lines
	v.DetailTop = clampTop(v.DetailTop, lines, room)
	return v
}

// applyDetail changes v by one key in the detail view and reports whether the
// key quits. room is the text room (DetailRoom). Up and Down scroll one line;
// PageUp and PageDown scroll room-1 lines, at least one; Home and End go to the
// top and to the last full page. Esc, q and Enter go back (back); Ctrl-C
// quits. The list state of v is not changed here, so it is kept as it was.
func (v View) applyDetail(k term.Key, room int) (View, bool) {
	page := max(room-1, 1)
	switch k {
	case term.KeyQuit:
		return v, true
	case term.KeyEsc, term.KeyQ, term.KeyEnter:
		return v.back(), false
	case term.KeyUp:
		return v.scrollTo(v.DetailTop-1, room), false
	case term.KeyDown:
		return v.scrollTo(v.DetailTop+1, room), false
	case term.KeyPageUp:
		return v.scrollTo(v.DetailTop-page, room), false
	case term.KeyPageDown:
		return v.scrollTo(v.DetailTop+page, room), false
	case term.KeyHome:
		return v.scrollTo(0, room), false
	case term.KeyEnd:
		return v.scrollTo(v.detailLines, room), false
	}
	return v, false
}

// scrollTo sets DetailTop to top, kept between the first line and the last full
// page of the text in room rows.
func (v View) scrollTo(top, room int) View {
	v.DetailTop = clampTop(top, v.detailLines, room)
	return v
}
