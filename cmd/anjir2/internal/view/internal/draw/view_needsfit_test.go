package draw

import (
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
