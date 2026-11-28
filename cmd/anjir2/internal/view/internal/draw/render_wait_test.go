package draw

import (
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
)

const waitText = "architect waits for the user: a dialog is open in pane w8:pEX"

func waitSnapshot(withTask bool) board.Snapshot {
	needs := board.Group{Name: board.GroupNeeds, Waits: []board.Line{{Kind: "escalate", Text: waitText}}}
	if withTask {
		needs.Items = []board.Item{{ID: "T-4", Title: "fix the login", Tier: "reviewed", Status: "stopped", Created: at(14, 0, 0), Line: board.Line{Kind: "escalate", Text: "needs you"}}}
	}
	return board.Snapshot{
		Repo:   "/r/shop",
		Groups: []board.Group{needs, {Name: board.GroupWorking}, {Name: board.GroupDone}, {Name: board.GroupClosed}},
	}
}

// TestSeatWaitInNeedsBox: a seat wait alone draws the needs-you box, titled with
// its count, holding the "!" row; the strip counts it, and no group heading or
// row outside the box draws it. Height 8 is the compact frame.
func TestSeatWaitInNeedsBox(t *testing.T) {
	for _, height := range []int{40, 8} {
		got := frameLines(waitSnapshot(false), View{}, height, false)
		text := strings.Join(got, "\n")
		top := slices.IndexFunc(got, func(l string) bool { return strings.HasPrefix(l, "╭─ ! needs you ─ 1 dialog ─") })
		row := slices.IndexFunc(got, func(l string) bool { return strings.HasPrefix(l, "│ ! "+waitText+" ") })
		if top < 0 || row != top+1 || !strings.HasPrefix(got[row+1], "╰") {
			t.Errorf("height %d: box top %d, wait row %d:\n%s", height, top, row, text)
		}
		if strings.Count(text, waitText) != 1 || !strings.Contains(text, " NEEDS YOU 1 ") || strings.Contains(text, "NEEDS YOU (") {
			t.Errorf("height %d: wrong frame:\n%s", height, text)
		}
	}
}

// TestSeatWaitAfterStopsInBox: with a stopped task the box counts the stop and
// the dialog, the wait is the box's last item, after the stop, and the tickets
// box comes after the needs-you box.
func TestSeatWaitAfterStopsInBox(t *testing.T) {
	for _, height := range []int{40, 14} {
		text := strings.Join(frameLines(waitSnapshot(true), View{}, height, false), "\n")
		top := strings.Index(text, "╭─ ! needs you ─ 1 stop · 1 dialog ─")
		stop, wait, tickets := strings.Index(text, "│ ■ T-4"), strings.Index(text, "│ ! "+waitText), strings.Index(text, "╭─ tickets")
		if top < 0 || stop < top || wait < stop || tickets < wait {
			t.Errorf("height %d: order box %d, stop %d, wait %d, tickets %d:\n%s", height, top, stop, wait, tickets, text)
		}
	}
}

// TestNeedsWaitRows: the wait's text wraps at the box's inner width under a
// two-cell indent, the first row led by the red "!".
func TestNeedsWaitRows(t *testing.T) {
	l := board.Line{Kind: "escalate", Text: "architect waits for the user: a dialog is open in pane w8:pEX; answer it there · 2 queued messages, oldest 12m"}
	var got []string
	for _, r := range needsWaitRows(l, 60) {
		got = append(got, plainText(r.parts))
	}
	want := []string{
		"│ ! architect waits for the user: a dialog is open in pane │",
		"│   w8:pEX; answer it there · 2 queued messages, oldest    │",
		"│   12m                                                    │",
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if rows := needsWaitRows(l, 60); rows[0].parts[1].text != "! " || rows[0].parts[1].sgr != ticketRed {
		t.Errorf("first row lead %+v, want the red \"! \"", rows[0].parts[1])
	}
	// A word wider than the room, the pane id in a 16-cell box (room 10), is
	// broken across rows whole, never cut with "…".
	got = nil
	for _, r := range needsWaitRows(board.Line{Kind: "escalate", Text: "manager: dialog in pane w8:pSOMEWHERE"}, 16) {
		got = append(got, plainText(r.parts))
	}
	want = []string{
		"│ ! manager:   │",
		"│   dialog in  │",
		"│   pane       │",
		"│   w8:pSOMEWH │",
		"│   ERE        │",
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows at 16\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// A two-cell rune in a one-cell room (width 7) ends the breaking instead of
	// looping; boxRow cuts that row.
	if rows := needsWaitRows(board.Line{Text: "🐕🐕"}, 7); len(rows) != 1 {
		t.Errorf("two-cell runes in a one-cell room: %d rows, want 1", len(rows))
	}
}

// TestNeedsCountsDialogs: the title counts decisions, then stops, then dialogs,
// each only when not zero.
func TestNeedsCountsDialogs(t *testing.T) {
	for _, tc := range []struct {
		d, s, w int
		want    string
	}{
		{0, 0, 1, "1 dialog"},
		{1, 0, 0, "1 decision"},
		{2, 1, 2, "2 decisions · 1 stop · 2 dialogs"},
	} {
		if got := needsCounts(tc.d, tc.s, tc.w); got != tc.want {
			t.Errorf("needsCounts(%d, %d, %d) = %q, want %q", tc.d, tc.s, tc.w, got, tc.want)
		}
	}
}

func TestNoWaitsNoRow(t *testing.T) {
	s := waitSnapshot(true)
	s.Groups[0].Waits = nil
	text := strings.Join(frameLines(s, View{}, 40, false), "\n")
	if strings.Contains(text, waitText) {
		t.Errorf("frame shows the wait without Waits:\n%s", text)
	}
	s.Groups[0].Items = nil
	if text := strings.Join(frameLines(s, View{}, 40, false), "\n"); strings.Contains(text, "T-4") || strings.Contains(text, "NEEDS YOU") {
		t.Errorf("frame shows a task or a heading with none:\n%s", text)
	}
}

// TestWaitRowIsNotSelectableAndKeptByCompactFit: the wait row belongs to no task,
// so nothing selects it and the compact fit never gives it up: it is no detail
// row, so the body keeps it however short the room is. It sits in the needs-you
// box, above the card box of the one task.
func TestWaitRowIsNotSelectableAndKeptByCompactFit(t *testing.T) {
	if got := selectable(waitSnapshot(false), false, 40); len(got) != 0 {
		t.Errorf("selectable = %v", got)
	}
	s := waitSnapshot(true)
	var body []string
	for _, r := range bodyLines(s, 80, frameNow(), true, "", BodyRoom(s, 80, 6)) {
		body = append(body, plainText(r.parts))
	}
	if !slices.ContainsFunc(body, func(l string) bool { return strings.Contains(l, waitText) }) {
		t.Errorf("the wait row is not in the body:\n%s", strings.Join(body, "\n"))
	}
	// The needs box holds the wait under T-4, so height 14 shows it too.
	text := strings.Join(frameLines(s, View{}, 14, false), "\n")
	if !strings.Contains(text, waitText) {
		t.Errorf("wait row dropped:\n%s", text)
	}
}
