package draw

import (
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/term"

	"github.com/mfh7/anjir/v2/internal/board"
)

// historyChrome is the rows a history frame keeps for the box's top and bottom
// borders and the footer; the landing rows are the rest of the frame.
const historyChrome = 3

// HistoryRoom is the number of landing rows of a history frame of height rows.
func HistoryRoom(height int) int {
	return max(normHeight(height)-historyChrome, 0)
}

// applyHistory changes v by one key in the history view of s.History and
// reports whether the key quits. room is the history room (HistoryRoom). Up
// and Down move the selection by one landing; PageUp and PageDown by room-1,
// at least one; Home and End select the first and the last. Enter opens the
// detail of the selected landing's task when a DetailFunc is set, and going
// back from it returns here at the same row. Esc closes the history; q and
// Ctrl-C quit.
func (v View) applyHistory(k term.Key, s board.Snapshot, room int) (View, bool) {
	n := len(s.History)
	page := max(room-1, 1)
	switch k {
	case term.KeyQuit, term.KeyQ:
		return v, true
	case term.KeyEsc:
		v.Mode = ModeList
		return v, false
	case term.KeyUp:
		v.HistSel--
	case term.KeyDown:
		v.HistSel++
	case term.KeyPageUp:
		v.HistSel -= page
	case term.KeyPageDown:
		v.HistSel += page
	case term.KeyHome:
		v.HistSel = 0
	case term.KeyEnd:
		v.HistSel = n - 1
	}
	v.HistSel, v.HistTop = historyPlace(v.HistSel, v.HistTop, n, room)
	if k == term.KeyEnter && v.CanDetail && n > 0 {
		v = v.openDetail(s.History[v.HistSel].Task)
		v.fromHistory = true
	}
	return v, false
}

// historyPlace keeps sel within the n landings and moves top as little as it
// can so sel sits within room rows.
func historyPlace(sel, top, n, room int) (int, int) {
	sel = min(max(sel, 0), max(n-1, 0))
	top = clampTop(top, n, room)
	if room > 0 {
		top = spanInView(top, room, sel, sel)
	}
	return sel, clampTop(top, n, room)
}
