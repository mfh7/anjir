package draw

import (
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/term"

	"github.com/mfh7/anjir/v2/internal/board"
)

// detailView is a View open on task T-6 with ten text lines, shown in a text
// room of four rows, from the list position Selected T-6 and Top 2.
func detailView() View {
	return View{Selected: "T-6", Top: 2, Mode: ModeDetail, Open: "T-6", CanDetail: true, detailLines: 10}
}

// TestDetailKeysScroll: in the detail view Up and Down scroll one line, PageUp
// and PageDown scroll room-1 lines, Home and End go to the top and to the last
// full page, and scrolling stops at both ends.
func TestDetailKeysScroll(t *testing.T) {
	s, room := frameSnapshot(), 4
	steps := []struct {
		key  term.Key
		want int
	}{
		{term.KeyUp, 0},
		{term.KeyDown, 1},
		{term.KeyDown, 2},
		{term.KeyPageDown, 5},
		{term.KeyPageDown, 6},
		{term.KeyDown, 6},
		{term.KeyPageUp, 3},
		{term.KeyUp, 2},
		{term.KeyEnd, 6},
		{term.KeyHome, 0},
		{term.KeyUp, 0},
		{term.KeyPageDown, 3},
	}
	v := detailView()
	for _, st := range steps {
		var quit bool
		v, quit = v.Apply(st.key, s, room)
		if quit {
			t.Fatalf("key %v: quit", st.key)
		}
		if v.Mode != ModeDetail || v.Open != "T-6" {
			t.Fatalf("key %v: left the detail view: mode %v open %q", st.key, v.Mode, v.Open)
		}
		if v.DetailTop != st.want {
			t.Errorf("after key %v: DetailTop %d, want %d", st.key, v.DetailTop, st.want)
		}
	}
}

// TestDetailPageAtLeastOne: with a text room of one row a page is one line.
func TestDetailPageAtLeastOne(t *testing.T) {
	v := detailView()
	v, _ = v.Apply(term.KeyPageDown, frameSnapshot(), 1)
	if v.DetailTop != 1 {
		t.Errorf("PageDown in a room of 1: DetailTop %d, want 1", v.DetailTop)
	}
}

// TestDetailBackKeysKeepTheList: Esc, q and Enter in the detail view go back
// to the list; the selection and the list Top are kept.
func TestDetailBackKeysKeepTheList(t *testing.T) {
	s := frameSnapshot()
	for _, k := range []term.Key{term.KeyEsc, term.KeyQ, term.KeyEnter} {
		v, quit := detailView().Apply(k, s, 4)
		if quit {
			t.Errorf("key %v in the detail view quits", k)
		}
		if v.Mode != ModeList || v.Open != "" || v.DetailTop != 0 {
			t.Errorf("key %v: mode %v open %q detail top %d, want the list", k, v.Mode, v.Open, v.DetailTop)
		}
		if v.Selected != "T-6" || v.Top != 2 {
			t.Errorf("key %v: selected %q top %d, want T-6 and 2 kept", k, v.Selected, v.Top)
		}
	}
}

// TestDetailCtrlCQuits: Ctrl-C quits from the detail view.
func TestDetailCtrlCQuits(t *testing.T) {
	if _, quit := detailView().Apply(term.KeyQuit, frameSnapshot(), 4); !quit {
		t.Error("Ctrl-C in the detail view does not quit")
	}
}

// TestListEscQAndCtrlCQuit: in the list q and Ctrl-C quit, Esc does nothing (it
// is the footer's way back, not a quit), and Enter with no detail function
// changes nothing.
func TestListEscQAndCtrlCQuit(t *testing.T) {
	s, room := frameSnapshot(), BodyRoom(frameSnapshot(), 60, 40)
	v := View{Selected: "T-6"}
	if got, quit := v.Apply(term.KeyEsc, s, room); quit || got != v {
		t.Errorf("list: Esc quits %v or changes the view %+v, want %+v and no quit", quit, got, v)
	}
	for _, k := range []term.Key{term.KeyQ, term.KeyQuit} {
		if _, quit := v.Apply(k, s, room); !quit {
			t.Errorf("list: key %v does not quit", k)
		}
	}
	if got, quit := v.Apply(term.KeyEnter, s, room); quit || got != v {
		t.Errorf("Enter without a detail function: view %+v quit %v, want %+v unchanged", got, quit, v)
	}
}

// TestEnterOpensTheSelectedDetail: Enter on the selected task opens its detail
// at the first line, keeping the list selection; with no task Enter does nothing.
func TestEnterOpensTheSelectedDetail(t *testing.T) {
	s, room := frameSnapshot(), BodyRoom(frameSnapshot(), 60, 40)
	v := View{CanDetail: true, Selected: "T-6"}
	v, quit := v.Apply(term.KeyEnter, s, room)
	if quit || v.Mode != ModeDetail || v.Open != "T-6" || v.DetailTop != 0 {
		t.Errorf("Enter on T-6: mode %v open %q top %d quit %v, want the T-6 detail at line 0", v.Mode, v.Open, v.DetailTop, quit)
	}
	if v.Selected != "T-6" {
		t.Errorf("Enter: selected %q, want T-6 kept", v.Selected)
	}

	empty := View{CanDetail: true}
	if got, quit := empty.Apply(term.KeyEnter, board.Snapshot{}, room); quit || got.Mode != ModeList || got.Open != "" {
		t.Errorf("Enter on an empty list: mode %v open %q quit %v, want nothing", got.Mode, got.Open, quit)
	}
}

// TestDetailWithTextClamps: a longer text does not move DetailTop; a shorter
// one clamps it to its last full page.
func TestDetailWithTextClamps(t *testing.T) {
	v := detailView()
	v.DetailTop = 6
	if got := v.WithText(12, 4); got.DetailTop != 6 || got.detailLines != 12 {
		t.Errorf("longer text: top %d lines %d, want 6 and 12", got.DetailTop, got.detailLines)
	}
	if got := v.WithText(7, 4); got.DetailTop != 3 {
		t.Errorf("shorter text: top %d, want 3", got.DetailTop)
	}
	if got := v.WithText(2, 4); got.DetailTop != 0 {
		t.Errorf("text shorter than the room: top %d, want 0", got.DetailTop)
	}
}
