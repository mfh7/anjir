package draw

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/term"

	"github.com/mfh7/anjir/v2/internal/board"
)

// keyStep is one key of a view test and the selection it must leave.
type keyStep struct {
	key  term.Key
	want string
}

// applyAll applies the steps to v over snapshot s with room body rows and
// checks the selection after each.
func applyAll(t *testing.T, v View, s board.Snapshot, room int, steps []keyStep) View {
	t.Helper()
	for _, st := range steps {
		var quit bool
		v, quit = v.Apply(st.key, s, room)
		if quit {
			t.Fatalf("key %v: quit", st.key)
		}
		if v.Selected != st.want {
			t.Errorf("after key %v: selected %q, want %q", st.key, v.Selected, st.want)
		}
	}
	return v
}

// TestApplyUpDownStopAtTheEnds: the first Up keeps the first task, Down moves
// by one task through the display order, and Down at the last task stays on it.
// Only the tasks with a grid or by-name row are selectable: T-4, T-6, T-7; the
// finished rows are not.
func TestApplyUpDownStopAtTheEnds(t *testing.T) {
	s, room := frameSnapshot(), BodyRoom(frameSnapshot(), 60, 40)
	applyAll(t, View{}, s, room, []keyStep{
		{term.KeyUp, "T-4"},
		{term.KeyDown, "T-6"},
		{term.KeyDown, "T-7"},
		{term.KeyDown, "T-7"},
		{term.KeyUp, "T-6"},
		{term.KeyUp, "T-4"},
	})
}

// TestApplyPageAndHomeEnd: PageDown and PageUp move by bodyRows-1 tasks and stop
// at the ends; Home and End select the first and the last; with a room of one
// row a page is one task.
func TestApplyPageAndHomeEnd(t *testing.T) {
	s := frameSnapshot()
	applyAll(t, View{}, s, 4, []keyStep{
		{term.KeyPageDown, "T-7"},
		{term.KeyPageDown, "T-7"},
		{term.KeyPageUp, "T-4"},
		{term.KeyPageUp, "T-4"},
	})
	applyAll(t, View{}, s, 1, []keyStep{
		{term.KeyPageDown, "T-6"},
		{term.KeyPageDown, "T-7"},
	})
	applyAll(t, View{}, s, 4, []keyStep{
		{term.KeyEnd, "T-7"},
		{term.KeyHome, "T-4"},
		{term.KeyHome, "T-4"},
	})
}

// TestApplyCompactWalksTheTasks: in the compact layout the finished tasks have
// no rows, so the selection walks T-4, T-6, T-7.
func TestApplyCompactWalksTheTasks(t *testing.T) {
	s := frameSnapshot()
	v := View{}.Place(s, 60, 14)
	if !v.compact {
		t.Fatal("height 14 is not the compact layout")
	}
	v = applyAll(t, v, s, BodyRoom(s, 60, 14), []keyStep{
		{term.KeyEnd, "T-7"},
		{term.KeyDown, "T-7"},
		{term.KeyHome, "T-4"},
		{term.KeyDown, "T-6"},
	})
	if v.Selected != "T-6" {
		t.Errorf("selected %q, want T-6", v.Selected)
	}
}

// TestApplyEnterAndQuitKeys: Enter changes nothing; q and Ctrl-C quit (the key
// reports it), Esc does nothing in the list, and no other key quits.
func TestApplyEnterAndQuitKeys(t *testing.T) {
	s, room := frameSnapshot(), BodyRoom(frameSnapshot(), 60, 40)
	v := View{Selected: "T-6"}
	if got, quit := v.Apply(term.KeyEnter, s, room); quit || got != v {
		t.Errorf("Enter: view %+v quit %v, want %+v unchanged, no quit", got, quit, v)
	}
	for _, k := range []term.Key{term.KeyQuit, term.KeyQ} {
		if _, quit := v.Apply(k, s, room); !quit {
			t.Errorf("key %v does not quit", k)
		}
	}
	for _, k := range []term.Key{term.KeyUp, term.KeyDown, term.KeyPageUp, term.KeyPageDown, term.KeyHome, term.KeyEnd, term.KeyEnter} {
		if _, quit := v.Apply(k, s, room); quit {
			t.Errorf("key %v quits", k)
		}
	}
	if got, quit := v.Apply(term.KeyEsc, s, room); quit || got != v {
		t.Errorf("Esc: view %+v quit %v, want %+v unchanged, no quit", got, quit, v)
	}
}

// TestApplyRefreshKeepsSelectionByID: a refresh that adds a task keeps the
// selected task; when the selected task is gone the first task is selected.
func TestApplyRefreshKeepsSelectionByID(t *testing.T) {
	s := frameSnapshot()
	v := applyAll(t, View{}, s, BodyRoom(s, 60, 40), []keyStep{{term.KeyDown, "T-6"}, {term.KeyDown, "T-7"}})

	added := frameSnapshot()
	added.Groups[0].Items = append(added.Groups[0].Items, board.Item{ID: "T-9", Title: "new", Status: "stopped"})
	if got := v.Place(added, 60, 40); got.Selected != "T-7" {
		t.Errorf("after a refresh that adds T-9: selected %q, want T-7", got.Selected)
	}

	gone := frameSnapshot()
	gone.Groups[1].Items = gone.Groups[1].Items[:1]
	if got := v.Place(gone, 60, 40); got.Selected != "T-4" {
		t.Errorf("after a refresh that removes T-7: selected %q, want T-4", got.Selected)
	}
}

// TestApplyEmptySnapshot: a snapshot with no tasks keeps the selection empty,
// and no key panics or moves the view.
func TestApplyEmptySnapshot(t *testing.T) {
	var s board.Snapshot
	v := View{}.Place(s, 60, 40)
	for _, k := range []term.Key{term.KeyUp, term.KeyDown, term.KeyPageUp, term.KeyPageDown, term.KeyHome, term.KeyEnd, term.KeyEnter} {
		var quit bool
		v, quit = v.Apply(k, s, 10)
		if quit || v.Selected != "" || v.Top != 0 {
			t.Errorf("key %v on an empty snapshot: view %+v quit %v", k, v, quit)
		}
	}
}

// longList is a snapshot of n working tasks, each with a by-name or grid row in
// the full layout.
func longList(n int) board.Snapshot {
	var items []board.Item
	for i := 1; i <= n; i++ {
		items = append(items, board.Item{
			ID: fmt.Sprintf("T-%d", i), Title: "a task", Tier: "one-shot", Status: "working",
			Stages: []board.Stage{{Name: "write", State: board.StateActive}},
		})
	}
	return board.Snapshot{Repo: "/r/long", Groups: []board.Group{{Name: board.GroupWorking, Items: items}}}
}

// bodyWindow is the rows of the body a frame of room body rows draws: the body
// fills the room in both layouts; the fixed rows around it are not part of it.
func bodyWindow(compact bool, room int) int {
	return room
}

// checkWindow fails the test when the selected task's rows are not all inside
// the window of v, or when Top is outside the body.
func checkWindow(t *testing.T, s board.Snapshot, v View, room int) {
	t.Helper()
	window := bodyWindow(v.compact, room)
	body := bodyLines(s, 0, time.Time{}, v.compact, "", room)
	if v.Top < 0 || v.Top > max(len(body)-window, 0) {
		t.Errorf("selected %q: Top %d outside [0, %d]", v.Selected, v.Top, max(len(body)-window, 0))
	}
	first, last := itemSpan(body, v.Selected)
	if first < 0 {
		t.Fatalf("selected %q has no rows in the body", v.Selected)
	}
	if first < v.Top || last >= v.Top+window {
		t.Errorf("selected %q rows %d..%d outside the window [%d, %d)", v.Selected, first, last, v.Top, v.Top+window)
	}
}

// TestApplyTopFollowsTheSelection: on a list longer than the room, Top follows
// the selection down and up, and moves only as far as it must. The body is the
// card box, three rows per task and no "└" rows, so a list of 40 has 122 rows in
// a window of 35: the footer, the two header lines, the strip and the blank line
// under the strip. The box borders belong to no task, so End leaves the bottom
// border below the window and Home leaves the top border above it (E1: the border
// fix is a later ticket).
func TestApplyTopFollowsTheSelection(t *testing.T) {
	s := longList(40)
	room := BodyRoom(s, 60, 40)
	if room != 35 {
		t.Fatalf("BodyRoom %d, want 35", room)
	}
	if n := len(bodyLines(s, 0, time.Time{}, false, "", room)); n != 122 {
		t.Fatalf("body has %d rows, want the card box's 122", n)
	}
	v := View{}.Place(s, 60, 40)
	v = applyAll(t, v, s, room, []keyStep{{term.KeyEnd, "T-40"}})
	if v.Top != 86 {
		t.Errorf("End: Top %d, want 86 (T-40's last row at the window's last row)", v.Top)
	}
	checkWindow(t, s, v, room)
	v = applyAll(t, v, s, room, []keyStep{{term.KeyUp, "T-39"}})
	if v.Top != 86 {
		t.Errorf("Up to T-39 moved Top to %d, want 86: T-39 is inside the window", v.Top)
	}
	v = applyAll(t, v, s, room, []keyStep{{term.KeyHome, "T-1"}})
	if v.Top != 1 {
		t.Errorf("Home: Top %d, want 1 (T-1's head row first, the top border above)", v.Top)
	}
	v = applyAll(t, v, s, room, []keyStep{{term.KeyHome, "T-1"}})
	if v.Top != 1 {
		t.Errorf("Home again moved Top to %d", v.Top)
	}
	checkWindow(t, s, v, room)
}

// TestApplyTopInvariantForEveryStep: with every key of a walk over the lists,
// the selected task is inside the window and Top is inside the body, in both
// layouts.
func TestApplyTopInvariantForEveryStep(t *testing.T) {
	for _, tc := range []struct {
		name   string
		s      board.Snapshot
		height int
	}{
		{"long list full", longList(20), 40},
		{"long list compact", longList(12), 14},
		{"frame full", frameSnapshot(), 40},
		{"frame compact", frameSnapshot(), 14},
	} {
		room := BodyRoom(tc.s, 60, tc.height)
		v := View{}.Place(tc.s, 60, tc.height)
		walk := []term.Key{term.KeyDown, term.KeyDown, term.KeyDown, term.KeyDown, term.KeyDown, term.KeyDown, term.KeyDown, term.KeyDown, term.KeyDown, term.KeyDown,
			term.KeyDown, term.KeyDown, term.KeyDown, term.KeyDown, term.KeyDown, term.KeyDown, term.KeyDown, term.KeyDown, term.KeyDown, term.KeyDown,
			term.KeyUp, term.KeyUp, term.KeyUp, term.KeyPageDown, term.KeyPageDown, term.KeyPageUp, term.KeyEnd, term.KeyHome, term.KeyPageDown, term.KeyUp}
		for _, k := range walk {
			v, _ = v.Apply(k, tc.s, room)
			if v.Selected == "" {
				t.Fatalf("%s: no task selected", tc.name)
			}
			checkWindow(t, tc.s, v, room)
		}
	}
}

// TestRenderViewHonorsSelectionAndTop: RenderView draws the body from Top, and
// the selected task's head row is marked with ">" after its glyph, while a stale
// selection is not marked.
func TestRenderViewHonorsSelectionAndTop(t *testing.T) {
	s := longList(20)
	v := View{Selected: "T-20", Top: 9}
	lines := strings.Split(RenderView(s, v, 60, 40, frameNow(), false), "\n")
	marked := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "│ ▸>T-20  write") })
	if marked < 0 {
		t.Fatalf("selected T-20 not marked at its head row:\n%s", strings.Join(lines, "\n"))
	}
	if row := lines[marked]; !strings.HasSuffix(row, " │") || Cells(row) != 60 {
		t.Errorf("marked row is not the box's full row: %q", row)
	}
	stale := strings.Split(RenderView(s, View{Selected: "T-99"}, 60, 40, frameNow(), false), "\n")
	for _, line := range stale {
		if strings.HasPrefix(line, ">") || strings.Contains(line, "│ ■>") || strings.Contains(line, "│ ▸>") {
			t.Errorf("stale selection marked %q", line)
		}
	}
}
