package draw

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"

	"github.com/mfh7/anjir/v2/internal/board"
)

// TestShortFrameNeedsBoxFirst: on a short frame a fresh view shows the body
// from the top, the needs-you box with its title first, although the first
// task is selected; a move key hands Top to the selection as before; a
// selection that leaves the board makes the view fresh again (D-1608, option A).
func TestShortFrameNeedsBoxFirst(t *testing.T) {
	const title = "╭─ ! needs you ─ 1 stop ───────────────────────────────────╮"
	frame := func(t *testing.T, s board.Snapshot, v View, h int) []string {
		t.Helper()
		return strings.Split(RenderView(s, v, 60, h, wideNow(), false), "\n")
	}
	s := needsMainSnap()

	t.Run("fresh 60x8", func(t *testing.T) {
		v := View{}.Place(s, 60, 8)
		if v.Selected != "T-571" || v.Top != 0 {
			t.Fatalf("fresh: selected %q, Top %d; want T-571 and 0", v.Selected, v.Top)
		}
		got := frame(t, s, v, 8)[3:7]
		want := []string{
			title,
			"│ ■ T-571                          stopped 05:39 at review │",
			`│   LANDMODE L4b1 "board ready row" · 30m13                │`,
			"│   why   user USR-2498: no board UI change from words     │",
		}
		if !slices.Equal(got, want) {
			t.Errorf("fresh 60x8 body\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("fresh 60x12", func(t *testing.T) {
		v := View{}.Place(s, 60, 12)
		if got := frame(t, s, v, 12)[3]; got != title {
			t.Errorf("fresh 60x12 row 3 = %q, want the box title", got)
		}
	})

	t.Run("after Down", func(t *testing.T) {
		room := BodyRoom(s, 60, 8)
		v := applyAll(t, View{}.Place(s, 60, 8), s, room, []keyStep{{term.KeyDown, "T-572"}})
		checkWindow(t, s, v, room)
		got := frame(t, s, v, 8)[3:7]
		want := []string{
			"│ ▸>T-572  review 8m25                               31m09 │",
			`│   DEGEN1c1 "seat odd detection"                          │`,
			"│   brief ✓ › write ✓ › test ✓ › review ▸ › land ·         │",
			"╰──────────────────────────────────────────────────────────╯",
		}
		if !slices.Equal(got, want) {
			t.Errorf("after Down body\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("after Down and Up", func(t *testing.T) {
		room := BodyRoom(s, 60, 8)
		v := applyAll(t, View{}.Place(s, 60, 8), s, room, []keyStep{{term.KeyDown, "T-572"}, {term.KeyUp, "T-571"}})
		checkWindow(t, s, v, room)
		got := frame(t, s, v, 8)[3:7]
		want := []string{
			"╭─ tickets · 2 open ───────────────────────────────────────╮",
			"│ ■>T-571  review stopped                            30m13 │",
			`│   LANDMODE L4b1 "board ready row"                        │`,
			"│   brief ✓ › write ✓ › test ✓ › review ■ › land ·         │",
		}
		if !slices.Equal(got, want) {
			t.Errorf("after Down, Up body\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("selection leaves the board", func(t *testing.T) {
		room := BodyRoom(s, 60, 8)
		v := applyAll(t, View{}.Place(s, 60, 8), s, room, []keyStep{{term.KeyDown, "T-572"}})
		if v.Top == 0 {
			t.Fatalf("after Down Top is 0; the case needs a scrolled view")
		}
		gone := needsMainSnap()
		for gi := range gone.Groups {
			gone.Groups[gi].Items = slices.DeleteFunc(gone.Groups[gi].Items, func(it board.Item) bool { return it.ID == "T-572" })
		}
		v = v.Place(gone, 60, 8)
		if v.Selected != "T-571" || v.Top != 0 || v.moved {
			t.Fatalf("after T-572 left: selected %q, Top %d, moved %v; want T-571, 0, false", v.Selected, v.Top, v.moved)
		}
		if got := frame(t, gone, v, 8)[3]; got != title {
			t.Errorf("after T-572 left row 3 = %q, want the box title", got)
		}
	})
}

// TestScrollPastTheTasks: rows of the needs-you box that belong to no task, the
// open questions, are all reachable in a pane shorter than the box: Up at the
// first task scrolls to the title one row at a time, Down scrolls back to the
// task and then selects the next one. A board with questions and no task
// scrolls too.
func TestScrollPastTheTasks(t *testing.T) {
	const width, height = 60, 12
	s := needsMainSnap()
	for i := range 4 {
		s.Questions = append(s.Questions, fmt.Sprintf("D-%d %s", 9001+i, strings.Repeat("a long open question ", 8)))
	}
	none := s
	none.Groups = nil
	for _, tc := range []struct {
		name string
		s    board.Snapshot
	}{{"tasks", s}, {"no task", none}} {
		t.Run(tc.name, func(t *testing.T) {
			room := BodyRoom(tc.s, width, height)
			ids := selectable(tc.s, isCompact(normHeight(height)), room)
			v := View{}.Place(tc.s, width, height)
			press := func(k term.Key) {
				t.Helper()
				old := v
				v, _ = v.Apply(k, tc.s, room)
				if v.scrolled && k != term.KeyPageUp && max(v.Top-old.Top, old.Top-v.Top) > 1 {
					t.Fatalf("Top went from %d to %d, want one row", old.Top, v.Top)
				}
				// The next tick places the view again and keeps the scroll.
				if p := v.Place(tc.s, width, height); p.Top != v.Top {
					t.Fatalf("Top %d after the next tick, want %d", p.Top, v.Top)
				}
			}
			seen := map[string]bool{}
			look := func() {
				for line := range strings.SplitSeq(RenderView(tc.s, v, width, height, wideNow(), false), "\n") {
					for _, id := range []string{"needs you", "D-9001", "D-9002", "D-9003", "D-9004"} {
						seen[id] = seen[id] || strings.Contains(line, id)
					}
				}
			}
			// Up and PageUp on a fresh view keep the box title on screen.
			for _, k := range []term.Key{term.KeyUp, term.KeyPageUp} {
				if up, _ := v.Apply(k, tc.s, room); up.Top != 0 || up.Selected != v.Selected {
					t.Fatalf("key %v on a fresh view: Top %d, selected %q; want 0 and %q", k, up.Top, up.Selected, v.Selected)
				}
			}
			if len(ids) > 0 {
				press(term.KeyDown)
				press(term.KeyUp)
				if v.Selected != ids[0] || v.Top == 0 {
					t.Fatalf("selected %q, Top %d; want %s below the box top", v.Selected, v.Top, ids[0])
				}
				for range 60 {
					press(term.KeyUp)
					look()
				}
				if v.Top != 0 || v.Selected != ids[0] {
					t.Fatalf("after Up: Top %d, selected %q; want 0 and %s", v.Top, v.Selected, ids[0])
				}
				for i := 0; i < 60 && v.Selected == ids[0]; i++ {
					press(term.KeyDown)
				}
				if v.Selected != ids[1] || v.scrolled {
					t.Fatalf("after Down: selected %q, scrolled %v; want %s, false", v.Selected, v.scrolled, ids[1])
				}
			} else {
				for range 60 {
					look()
					press(term.KeyDown)
				}
				if v.Top == 0 {
					t.Fatal("Down did not scroll a board with no task")
				}
				bottom := v.Top
				if press(term.KeyPageUp); v.Top != max(bottom-room+1, 0) {
					t.Fatalf("PageUp: Top %d, want a page above %d", v.Top, bottom)
				}
				if v, _ = v.Apply(term.KeyPageDown, tc.s, room); v.Top != bottom {
					t.Fatalf("PageDown: Top %d, want %d", v.Top, bottom)
				}
			}
			for _, id := range []string{"needs you", "D-9001", "D-9002", "D-9003", "D-9004"} {
				if !seen[id] {
					t.Errorf("%q never on screen", id)
				}
			}
		})
	}
}
