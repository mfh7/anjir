package draw

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/term"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The tight wide frame: a pane of wideWidth cells or more that is too narrow for
// the tickets box's columns draws its open tasks as the narrow ticket card, in a
// "tickets · <n> open" box (D-716, D-628). The box is BL3b's cardsBox; this file
// pins what frameSections makes of it.

// tightFourCellIDs relabels every id of s to four cells, "T-4" to "T-44", so a
// frame can be drawn with four-cell ids. The box's id column is as wide for
// them as for the frameSnapshot's three-cell ids, because "task" is four cells.
func tightFourCellIDs(s board.Snapshot) board.Snapshot {
	rename := func(id string) string {
		if n, ok := strings.CutPrefix(id, "T-"); ok {
			return "T-4" + n
		}
		return id
	}
	for gi := range s.Groups {
		for ii := range s.Groups[gi].Items {
			s.Groups[gi].Items[ii].ID = rename(s.Groups[gi].Items[ii].ID)
		}
	}
	for i := range s.FlowLast {
		s.FlowLast[i].ID = rename(s.FlowLast[i].ID)
	}
	for i := range s.Team {
		s.Team[i].Task = rename(s.Team[i].Task)
	}
	for i := range s.Activity {
		s.Activity[i].Task = rename(s.Activity[i].Task)
	}
	return s
}

// tightCardRows is the rows of a card box as the plain frame draws them.
func tightCardRows(rows []row) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, plainText(r.parts))
	}
	return out
}

// tightFrame is one frame's lines, split.
func tightFrame(s board.Snapshot, v View, width, height int, now time.Time, color bool) []string {
	return strings.Split(RenderView(s, v, width, height, now, color), "\n")
}

// tightHasCardBox reports whether frame draws the card box: a tickets box whose
// first row is a task's card head, with no column header above it.
func tightHasCardBox(frame string) bool {
	lines := strings.Split(frame, "\n")
	i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "╭─ tickets") })
	if i < 0 || i+1 >= len(lines) {
		return false
	}
	return !strings.HasPrefix(lines[i+1], "│   task")
}

// tightHasGridOrByName reports whether frame draws a grid header or a by-name
// row: the two bodies a tight frame replaces with the card box.
func tightHasGridOrByName(frame string) bool {
	for _, line := range strings.Split(frame, "\n") {
		if strings.HasPrefix(line, "task  title") || strings.HasPrefix(line, "  task  title") {
			return true
		}
		if strings.HasPrefix(strings.TrimPrefix(line, "> "), "T-") {
			return true
		}
	}
	return false
}

// TestTightFrameDrawsCards: a non-idle wide frame below the tickets box's
// boundary draws the needs-you box of T-4, one blank, then the card box of every
// open task, and the frame's other rows are unchanged: the wide header, the count
// strip, the blank line under it, then the body, then the footer. The body ends
// with the seats box after one blank where the room holds it; the shorter frame
// gives both gaps and the seats box up to keep the cards.
func TestTightFrameDrawsCards(t *testing.T) {
	s, now := frameSnapshot(), frameNow()
	tasks, _ := taskItems(s)
	for _, tc := range []struct {
		width, height int
		// side and gaps say what the fit keeps: 96x40 holds the blank between
		// the two boxes and the seats box above the footer, and 80x24 gives the
		// gaps up first and then the seats box, to keep the cards.
		side, gaps bool
	}{{96, 40, true, true}, {80, 24, false, false}} {
		width, height := tc.width, tc.height
		lines := tightFrame(s, View{}, width, height, now, false)
		if !strings.HasPrefix(lines[0], "ʕ•ᴥ•ʔ AnjiR! shop") || !strings.HasPrefix(lines[1], " NEEDS YOU 1") || lines[2] != "" {
			t.Fatalf("%dx%d: the fixed rows above the body changed:\n%s", width, height, strings.Join(lines, "\n"))
		}
		needs := tightCardRows(needsBox(s, width, now))
		want := tightCardRows(cardsBox(s, tasks, width, now))
		var side []string
		if tc.side {
			side = append(side, "")
			for _, sec := range sideSections(s, width, now) {
				side = append(side, tightCardRows(sec.rows)...)
			}
		}
		gap := 0
		if tc.gaps {
			gap = 1
		}
		// The needs box, the blank under it, the card box and the side rows:
		// 30 lines at 96x40 and 21 at 80x24.
		if len(lines) != len(needs)+gap+len(want)+len(side)+4 {
			t.Fatalf("%dx%d: %d lines, want %d: the header, the strip, the blank, the needs box's %d rows, %d gap rows, %d box rows, %d side rows and the footer",
				width, height, len(lines), len(needs)+gap+len(want)+len(side)+4, len(needs), gap, len(want), len(side))
		}
		if got := lines[3 : 3+len(needs)]; !slices.Equal(got, needs) {
			t.Errorf("%dx%d: the body does not open with the needs box\n got:\n%s\nwant:\n%s",
				width, height, strings.Join(got, "\n"), strings.Join(needs, "\n"))
		}
		if tc.gaps {
			if got := lines[3+len(needs)]; got != "" {
				t.Errorf("%dx%d: line %d is not the blank under the needs box: %q", width, height, 3+len(needs), got)
			}
		}
		cardAt := 3 + len(needs) + gap
		if got := lines[cardAt : cardAt+len(want)]; !slices.Equal(got, want) {
			t.Errorf("%dx%d: the body is not the card box\n got:\n%s\nwant:\n%s",
				width, height, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		end := cardAt + len(want)
		if got := lines[end : end+len(side)]; !slices.Equal(got, side) {
			t.Errorf("%dx%d: the body does not end with the seats box after one blank\n got:\n%s\nwant:\n%s",
				width, height, strings.Join(got, "\n"), strings.Join(side, "\n"))
		}
		for _, row := range want {
			if n := Cells(row); n != width {
				t.Errorf("%dx%d: box row of %d cells, want the pane's %d: %q", width, height, n, width, row)
			}
		}
		if last := lines[len(lines)-1]; !strings.HasPrefix(last, " ↑↓ select") {
			t.Errorf("%dx%d: the footer is not the last line: %q", width, height, last)
		}
	}
	// Five-cell ids: the boundary moves one cell to the right.
	main := mainTicketsSnap()
	frame := RenderView(main, View{}, 97, 40, wideNow(), false)
	if !tightHasCardBox(frame) {
		t.Errorf("the frame at 97 columns with five-cell ids draws no card box:\n%s", frame)
	}
	if !strings.Contains(frame, "│ ■ T-571") {
		t.Errorf("the card box lacks T-571's head row:\n%s", frame)
	}
	frame = RenderView(main, View{}, 98, 40, wideNow(), false)
	if !slices.ContainsFunc(strings.Split(frame, "\n"), func(l string) bool {
		return strings.HasPrefix(l, "│   task   title")
	}) {
		t.Errorf("the frame at 98 columns draws no tickets box:\n%s", frame)
	}
}

// TestTightFrameBoundary: the card box holds from wideWidth up to the last pane
// below the tickets box's boundary, and the box itself from that boundary on, for
// three-, four- and five-cell ids. No non-idle frame below the boundary draws a
// grid header or a by-name row.
func TestTightFrameBoundary(t *testing.T) {
	cases := []struct {
		name           string
		snap           board.Snapshot
		now            time.Time
		card, boxWidth int
	}{
		{"3-cell ids", frameSnapshot(), frameNow(), 96, 97},
		{"4-cell ids", tightFourCellIDs(frameSnapshot()), frameNow(), 96, 97},
		{"5-cell ids", mainTicketsSnap(), wideNow(), 97, 98},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tasks, _ := taskItems(c.snap)
			if _, ok := ticketLayout(tasks, c.card-4, c.now); ok {
				t.Fatalf("ticketLayout says the box fits at %d columns", c.card)
			}
			if _, ok := ticketLayout(tasks, c.boxWidth-4, c.now); !ok {
				t.Fatalf("ticketLayout says the box does not fit at %d columns", c.boxWidth)
			}
			frame := RenderView(c.snap, View{}, c.card, 40, c.now, false)
			if !tightHasCardBox(frame) {
				t.Errorf("%d columns: no card box:\n%s", c.card, frame)
			}
			frame = RenderView(c.snap, View{}, c.boxWidth, 40, c.now, false)
			if !slices.ContainsFunc(strings.Split(frame, "\n"), func(l string) bool {
				return strings.HasPrefix(l, "│   task")
			}) {
				t.Errorf("%d columns: no tickets box:\n%s", c.boxWidth, frame)
			}
			// Below the boundary every non-idle frame is the card box, with and
			// without a selection, and none keeps a grid or by-name row.
			sels := []string{""}
			if ids := selectable(c.snap, false, 40); len(ids) > 0 {
				sels = append(sels, ids[0])
			}
			for width := wideWidth; width < c.boxWidth; width++ {
				for _, sel := range sels {
					got := RenderView(c.snap, View{Selected: sel}, width, 40, c.now, false)
					if tightHasGridOrByName(got) {
						t.Errorf("%d columns sel %q: a grid or by-name row:\n%s", width, sel, got)
					}
					if !tightHasCardBox(got) {
						t.Errorf("%d columns sel %q: no card box:\n%s", width, sel, got)
					}
				}
			}
		})
	}
}

// TestTightCardsSelection: Up and Down walk the card box's tasks; a plain frame
// marks the selected head row with ">" after its glyph and changes no other
// cell; with colours the content of that row, between the borders, is reversed,
// and the frame without its styles is the unselected plain frame.
func TestTightCardsSelection(t *testing.T) {
	s := frameSnapshot()
	room := BodyRoom(s, 80, 40)
	v := View{}.Place(s, 80, 40)
	if v.Selected != "T-4" {
		t.Fatalf("Place selects %q, want the first card T-4", v.Selected)
	}
	var seen []string
	for range 3 {
		seen = append(seen, v.Selected)
		v, _ = v.Apply(term.KeyDown, s, room)
	}
	if want := []string{"T-4", "T-6", "T-7"}; !slices.Equal(seen, want) {
		t.Errorf("Down walk %v, want %v", seen, want)
	}
	if got := v.Selected; got != "T-7" {
		t.Errorf("Down stops at the last card: selected %q, want T-7", got)
	}
	for range 2 {
		v, _ = v.Apply(term.KeyUp, s, room)
	}
	if got := v.Selected; got != "T-4" {
		t.Errorf("Up from the last card selects %q, want T-4", got)
	}

	unmarked := Render(s, 80, 40, frameNow(), false)
	for _, tc := range []struct{ sel, want string }{
		{"T-4", "■>T-4"},
		{"T-6", "▸>T-6"},
		{"T-7", "▸>T-7"},
	} {
		plain := RenderView(s, View{Selected: tc.sel}, 80, 40, frameNow(), false)
		got, want := strings.Split(plain, "\n"), strings.Split(unmarked, "\n")
		if len(got) != len(want) {
			t.Fatalf("%s: %d lines, want %d", tc.sel, len(got), len(want))
		}
		changed := 0
		for i := range got {
			if got[i] == want[i] {
				continue
			}
			changed++
			if !strings.Contains(got[i], tc.want) {
				t.Errorf("%s: the changed row is not the selected head row: %q", tc.sel, got[i])
			}
		}
		if changed != 1 {
			t.Errorf("%s: %d rows differ from the unselected frame, want 1", tc.sel, changed)
		}
		marked := 0
		for _, line := range got {
			if strings.Contains(line, ">") {
				marked++
			}
		}
		if marked != 1 {
			t.Errorf("%s: %d marked rows, want 1:\n%s", tc.sel, marked, plain)
		}

		colored := RenderView(s, View{Selected: tc.sel}, 80, 40, frameNow(), true)
		if stripped := sgrRE.ReplaceAllString(colored, ""); stripped != unmarked {
			t.Errorf("%s: the colours of the selection change the text\n got:\n%s\nwant:\n%s", tc.sel, stripped, unmarked)
		}
		reversed := 0
		for _, line := range strings.Split(colored, "\n") {
			if !strings.Contains(line, reverseSGR) {
				continue
			}
			reversed++
			if !strings.HasPrefix(line, dim+"│ "+reset) || !strings.HasSuffix(line, dim+" │"+reset) {
				t.Errorf("%s: the selected row reverses its border: %q", tc.sel, line)
			}
			if n := utf8.RuneCountInString(sgrRE.ReplaceAllString(line, "")); n != 80 {
				t.Errorf("%s: reversed row of %d runes, want the pane's 80", tc.sel, n)
			}
		}
		if reversed != 1 {
			t.Errorf("%s: %d reversed rows, want 1", tc.sel, reversed)
		}
	}
}

// TestTightIdleKeepsTodayBody: an idle board below the box's boundary keeps
// today's body byte for byte (Q2 b): the dim grid in the full layout and the
// by-name rows in the compact one, and no card box at any tight size. The seats
// box follows the body after one blank, at its own width. The goldens are main
// aaa40ef's body, and their strip gains the zero odd-output count of BL4d2.
func TestTightIdleKeepsTodayBody(t *testing.T) {
	s := idleSnapshot()
	for _, tc := range []struct {
		height int
		want   []string
	}{
		{40, []string{
			"ʕ•ᴥ•ʔ AnjiR! shop                                         watchdog ○ off   14:05",
			" NOTHING OPEN    ▸ 0 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output",
			"",
			"task  title                 tier      write test review fix verify land    time",
			"T-4   fourth                one-shot    ✓    ✓     -     -    -     ✓    10m00s",
			"T-3   third                 one-shot    ✓    ✗     -     -    -     ·    10m00s",
			"T-2   second                one-shot    ✓    ✓     -     -    -     ✓    10m00s",
			"",
			"╭─ seats ───────────────────────────────────╮",
			"│ ○ code-writer    pi qwen             idle │",
			"╰───────────────────────────────────────────╯",
			" ↑↓ select   enter details   esc back   q quit                      board 80×40",
		}},
		{14, []string{
			"ʕ•ᴥ•ʔ AnjiR! shop                                         watchdog ○ off   14:05",
			" NOTHING OPEN    ▸ 0 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output",
			"T-4 ✓ land  fourth                                                       10m00s",
			"T-3 ✗ test  third                                                        10m00s",
			"T-2 ✓ land  second                                                       10m00s",
			"",
			"╭─ seats ───────────────────────────────────╮",
			"│ ○ code-writer    pi qwen             idle │",
			"╰───────────────────────────────────────────╯",
			" ↑↓ select   enter details   esc back   q quit                      board 80×14",
		}},
	} {
		if got := tightFrame(s, View{}, 80, tc.height, frameNow(), false); !slices.Equal(got, tc.want) {
			t.Errorf("idle frame 80x%d changed\n got:\n%s\nwant:\n%s",
				tc.height, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
		}
	}
	for width := wideWidth; width <= 96; width++ {
		for height := 3; height <= 40; height++ {
			for _, line := range tightFrame(s, View{}, width, height, frameNow(), false) {
				if strings.HasPrefix(line, "╭─ tickets") {
					t.Fatalf("idle frame %dx%d draws a card box: %q", width, height, line)
				}
			}
		}
	}
}

// TestTightCardsFitDropsDetailRowsFirst: a tight frame too short for its cards
// gives up the detail rows of the lowest task ids first and never a border, a
// head, a title or a track row (n-fit), and its needs-you box of T-566 and T-565
// and its heads-up box of the ready T-567 (the wide form, three rows) stay whole
// above them. The gaps go before any other row, the one above the seats box
// first, then the one above the card box, then the one above the heads-up box;
// the seats box itself goes after the gaps and before any detail row. No height
// below 41 has the room for the seats box and its blank, so the frame shows none
// of its rows there. The detail order is the fit order: T-562's land row, then
// T-567's ready row, T-569's now row and T-570's now row. The frame is never
// taller than its height.
func TestTightCardsFitDropsDetailRowsFirst(t *testing.T) {
	s, now := busyCardSnap(), busyNow()
	tasks, _ := taskItems(s)
	box := cardsBox(s, tasks, 80, now)
	var details []int // the box's detail rows, in the order the fit gives them up
	for i, r := range box {
		if r.drop == dropJoinRow {
			details = append(details, i)
		}
	}
	if len(details) != 4 {
		t.Fatalf("the busy board's card box has %d detail rows, want 4", len(details))
	}
	// The fit order is the lowest id first.
	slices.SortStableFunc(details, func(a, b int) int { return board.IDCmp(box[a].id, box[b].id) })
	// One detail row per task: T-562's land row, T-567's ready row, T-569's now
	// row and T-570's now row.
	wantIDs := []string{"T-562", "T-567", "T-569", "T-570"}
	for i, at := range details {
		if got := box[at].id; got != wantIDs[i] {
			t.Fatalf("detail row %d belongs to %q, want %q", i, got, wantIDs[i])
		}
	}
	needs := plainBox(needsBox(s, 80, now))
	// The ready task T-567 draws the heads-up box between the needs box and
	// the card box (BL4d2).
	heads := plainBox(headsUpBox(s, 80))
	if len(heads) == 0 {
		t.Fatalf("the busy board draws no heads-up box")
	}
	// The seats box the wide body ends with, after one blank.
	var side []string
	for _, sec := range sideSections(s, 80, now) {
		side = append(side, plainBox(sec.rows)...)
	}
	if len(side) == 0 {
		t.Fatalf("the busy board draws no seats box at 80 columns")
	}
	for height := 12; height <= 40; height++ {
		room := BodyRoom(s, 80, height)
		body := bodyLines(s, 80, now, isCompact(height), "", room)
		// The fit gives up the gaps from the bottom up before any other row,
		// then the seats box, and only then a detail row. What fits keeps the
		// most details: the highest ids stay.
		gapSide, gapCards, gapHeads, sideRows, drop := true, true, true, len(side), 0
		for {
			total := len(needs) + len(heads) + len(box) - drop + sideRows
			if gapHeads {
				total++
			}
			if gapCards {
				total++
			}
			if gapSide {
				total++
			}
			if total <= room || (!gapSide && !gapCards && !gapHeads && sideRows == 0 && drop == len(details)) {
				break
			}
			switch {
			case gapSide:
				gapSide = false
			case gapCards:
				gapCards = false
			case gapHeads:
				gapHeads = false
			case sideRows > 0:
				sideRows = 0
			default:
				drop++
			}
		}
		dropped := make(map[int]bool, drop)
		for _, at := range details[:drop] {
			dropped[at] = true
		}
		want := slices.Clone(needs)
		if gapHeads {
			want = append(want, "")
		}
		want = append(want, heads...)
		if gapCards {
			want = append(want, "")
		}
		for i, r := range box {
			if !dropped[i] {
				want = append(want, plainText(r.parts))
			}
		}
		if sideRows > 0 {
			if gapSide {
				want = append(want, "")
			}
			want = append(want, side[:sideRows]...)
		}
		got := make([]string, 0, len(body))
		for _, r := range body {
			got = append(got, plainText(r.parts))
		}
		if !slices.Equal(got, want) {
			t.Errorf("height %d (room %d): the body is not the needs box over the card box less %d detail rows\n got:\n%s\nwant:\n%s",
				height, room, drop, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if n := len(tightFrame(s, View{}, 80, height, now, false)); n > height {
			t.Errorf("height %d: the frame is %d lines", height, n)
		}
	}
}
