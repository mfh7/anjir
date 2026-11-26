package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/term"
	"github.com/mfh7/anjir/v2/internal/board"
)

// The frames of this file are the D-628 mockup's own. The box rows of the Main
// and Busy frames are the goldens of render_ticket_cells_test.go
// (mainTicketsGolden, busyTicketsGolden), after the named derivations of the
// BL2b brief; a frame puts them under the header, the count strip and the blank
// line of the wide layout, and above the footer.

// boxRange is the first and last line of the tickets box in a plain frame.
func boxRange(t *testing.T, frame string) (first, last int) {
	t.Helper()
	lines := strings.Split(frame, "\n")
	first = slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "╭─ tickets") })
	if first < 0 {
		t.Fatalf("no tickets box in the frame:\n%s", frame)
	}
	last = slices.IndexFunc(lines[first:], func(l string) bool { return strings.HasPrefix(l, "╰") })
	if last < 0 {
		t.Fatalf("the tickets box has no bottom border:\n%s", frame)
	}
	return first, first + last
}

// TestWideTicketsFrameMatchesMockup: at 110 columns the frames of the mockup's
// two boards draw its tickets box byte for byte: the 10 rows of Main and the 17
// of Busy, each 110 cells wide, with the seats and providers pair under the box
// and one blank row between them. The needs-you box of the stopped tasks stands
// between the blank line the wide layout puts under the count strip and the
// tickets box, one blank row under it: Main's T-571, whose Stop is zero in this
// fixture and so draws no why and no cause, and Busy's T-566 and T-565. Busy's
// ready task T-567 draws the heads-up box (BL4d2) between them, so its tickets
// box starts three rows lower. The mockup's full needs box is the golden of
// TestNeedsFrameMatchesMockup, and the heads-up box's is TestHeadsUpFrameMatchesMockup's.
func TestWideTicketsFrameMatchesMockup(t *testing.T) {
	cases := []struct {
		name   string
		snap   board.Snapshot
		now    time.Time
		height int
		rows   []string
	}{
		{"main", mainTicketsSnap(), wideNow(), 37, mainTicketsGolden},
		{"busy", busyDetailSnap(), busyNow(), 52, busyTicketsGolden},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			frame := RenderView(c.snap, View{Pane: "w8:p94"}, 110, c.height, c.now, false)
			first, last := boxRange(t, frame)
			lines := strings.Split(frame, "\n")
			if got := lines[first : last+1]; !slices.Equal(got, c.rows) {
				t.Errorf("box rows differ\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(c.rows, "\n"))
			}
			// The header, the count strip and the blank line under it come
			// first, then the needs-you box, a blank row, the heads-up box when
			// there is one, a blank row, and the tickets box.
			needs := len(needsBox(c.snap, 110, c.now))
			heads := len(headsUpBox(c.snap, 110))
			want := 3 + needs + 1 // the needs box and the blank under it
			if heads > 0 {
				want += heads + 1 // the heads-up box and its blank
			}
			if first != want || lines[2] != "" {
				t.Errorf("the box does not follow the needs box, the heads-up box of %d rows and their blanks: line %d, needs box of %d rows", heads, first, needs)
			}
			if !strings.HasPrefix(lines[3], "╭─ ! needs you") || lines[3+needs] != "" {
				t.Errorf("the needs box does not follow the blank line under the strip: %q, %q", lines[3], lines[3+needs])
			}
			// The footer follows the side rows after one blank, or the box
			// itself when the fit gave the side section up.
			sideRows := 0
			for _, sec := range sideSections(c.snap, 110, c.now) {
				sideRows += len(sec.rows)
			}
			footer := last + 1
			if sideRows > 0 {
				footer = last + 2 + sideRows
				if lines[last+1] != "" {
					t.Errorf("line %d under the box is not the blank above the side rows: %q", last+1, lines[last+1])
				}
			}
			if footer != len(lines)-1 || !strings.HasPrefix(lines[footer], " ↑↓ select") {
				t.Errorf("the footer does not follow the box and its %d side rows: line %d of %d",
					sideRows, footer, len(lines))
			}
			for _, row := range c.rows {
				if n := Cells(row); n != 110 {
					t.Errorf("golden row is %d cells, want 110: %q", n, row)
				}
			}
		})
	}
}

// TestWideTicketsOrder: the box and the selection follow the rank ■, ✗, ▸, ↻,
// ◆ and then the id, at every width; READY tasks are drawn and selectable.
func TestWideTicketsOrder(t *testing.T) {
	// The Busy board's groups are in the board's own order; the frame draws
	// them by rank.
	if got, want := taskIDs(busyDetailSnap()), []string{"T-566", "T-565", "T-569", "T-570", "T-562", "T-567"}; !slices.Equal(got, want) {
		t.Errorf("taskItems = %v, want %v", got, want)
	}
	if got := selectable(busyDetailSnap(), false, 40); !slices.Equal(got, []string{"T-566", "T-565", "T-569", "T-570", "T-562", "T-567"}) {
		t.Errorf("selectable = %v, want the drawn order", got)
	}
	lines := strings.Split(RenderView(busyDetailSnap(), View{}, 110, 52, busyNow(), false), "\n")
	var drawn []string
	for _, want := range []string{"■ T-566", "✗ T-565", "▸ T-569", "▸ T-570", "↻ T-562", "◆ T-567"} {
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, want) }) {
			t.Errorf("no row %q:\n%s", want, strings.Join(lines, "\n"))
		}
		drawn = append(drawn, strings.Fields(want)[1])
	}
	if !slices.Equal(drawn, taskIDs(busyDetailSnap())) {
		t.Errorf("rows are drawn %v, want %v", drawn, taskIDs(busyDetailSnap()))
	}

	// Two running tasks tie on the rank, so the id decides.
	tie := board.Snapshot{Groups: []board.Group{{Name: board.GroupWorking, Items: []board.Item{
		{ID: "T-9", Title: "the later one", Tier: "one-shot", Status: "working", Created: frameNow()},
		{ID: "T-8", Title: "the earlier one", Tier: "one-shot", Status: "working", Created: frameNow()},
	}}}}
	if got, want := taskIDs(tie), []string{"T-8", "T-9"}; !slices.Equal(got, want) {
		t.Errorf("tied tasks = %v, want %v", got, want)
	}
	// A READY task ranks after every running and applying one.
	mixed := board.Snapshot{Groups: []board.Group{
		{Name: board.GroupWorking, Items: []board.Item{
			{ID: "T-1", Status: "working", Stages: []board.Stage{{Name: "land", State: board.StateActive}}},
			{ID: "T-2", Status: "working"},
		}},
		{Name: board.GroupReady, Items: []board.Item{{ID: "T-3", Status: "ready"}}},
	}}
	if got, want := taskIDs(mixed), []string{"T-2", "T-1", "T-3"}; !slices.Equal(got, want) {
		t.Errorf("mixed tasks = %v, want %v", got, want)
	}
}

// TestWideTicketsSelection: Up and Down walk the box's task rows; a plain frame
// marks the selected row with ">" after its glyph and leaves every other row
// alone; with colours the content of the selected row, between the borders, is
// reversed, so the borders keep their cells.
func TestWideTicketsSelection(t *testing.T) {
	s := frameSnapshot()
	v := View{}.Place(s, 100, 40)
	if v.Selected != "T-4" {
		t.Fatalf("Place selects %q, want the first box row T-4", v.Selected)
	}
	var seen []string
	for range 3 {
		seen = append(seen, v.Selected)
		v, _ = v.Apply(term.KeyDown, s, BodyRoom(s, 100, 40))
	}
	if want := []string{"T-4", "T-6", "T-7"}; !slices.Equal(seen, want) {
		t.Errorf("Down walk %v, want %v", seen, want)
	}
	if got := v.Selected; got != "T-7" {
		t.Errorf("Down stops at the last task: selected %q, want T-7", got)
	}
	for range 2 {
		v, _ = v.Apply(term.KeyUp, s, BodyRoom(s, 100, 40))
	}
	if got := v.Selected; got != "T-4" {
		t.Errorf("Up from the last task selects %q, want T-4", got)
	}

	plain := RenderView(s, View{Selected: "T-6"}, 100, 40, frameNow(), false)
	marked := 0
	for _, line := range strings.Split(plain, "\n") {
		if strings.Contains(line, ">") {
			marked++
			if !strings.Contains(line, "▸>T-6") {
				t.Errorf("a row that is not the selected one is marked: %q", line)
			}
		}
	}
	if marked != 1 {
		t.Errorf("%d marked rows, want 1:\n%s", marked, plain)
	}

	colored := RenderView(s, View{Selected: "T-6"}, 100, 40, frameNow(), true)
	if got, want := sgrRE.ReplaceAllString(colored, ""), Render(s, 100, 40, frameNow(), false); got != want {
		t.Errorf("the colour of the selection changes the text\n got:\n%s\nwant:\n%s", got, want)
	}
	reversed := 0
	for _, line := range strings.Split(colored, "\n") {
		if !strings.Contains(line, reverseSGR) {
			continue
		}
		reversed++
		if !strings.HasPrefix(line, dim+"│ "+reset) || !strings.HasSuffix(line, dim+" │"+reset) {
			t.Errorf("the selected row reverses its border: %q", line)
		}
		if plain := sgrRE.ReplaceAllString(line, ""); !strings.Contains(plain, "▸ T-6") {
			t.Errorf("the reversed row is not the selected one: %q", line)
		}
	}
	if reversed != 1 {
		t.Errorf("%d reversed rows, want 1", reversed)
	}
}

// TestWideIdleHasNoTicketsBox: an idle board draws no tickets box at any width
// from 61 to 200 (Q4 a); the frame keeps its header, its strip and its footer.
func TestWideIdleHasNoTicketsBox(t *testing.T) {
	s := idleSnapshot()
	for width := wideWidth; width <= 200; width++ {
		frame := RenderView(s, View{}, width, 40, frameNow(), false)
		if strings.Contains(frame, "╭─ tickets") {
			t.Fatalf("width %d: the idle frame draws a tickets box:\n%s", width, frame)
		}
		lines := strings.Split(frame, "\n")
		if !strings.HasPrefix(lines[0], "ʕ•ᴥ•ʔ AnjiR! shop") || !strings.HasPrefix(lines[len(lines)-1], " ↑↓ select") {
			t.Fatalf("width %d: the idle frame lost its header or its footer:\n%s", width, frame)
		}
	}
	// Below the box boundary the idle board keeps today's dim grid, so the last
	// finished tasks stay visible there.
	if frame := RenderView(s, View{}, 80, 40, frameNow(), false); !strings.Contains(frame, "T-4   fourth") {
		t.Errorf("the idle frame at 80 columns lost its grid:\n%s", frame)
	}
	// At the box's widths those rows would stand where the box does, and no
	// frame shows a task twice, so the idle board draws none of them.
	if frame := RenderView(s, View{}, 110, 40, frameNow(), false); strings.Contains(frame, "T-4   fourth") || strings.Contains(frame, "T-3   third") {
		t.Errorf("the idle frame at 110 columns draws the last finished tasks:\n%s", frame)
	}
}

// TestWideBoxRowsFillThePane: a row of the tickets box fills the pane's last
// cell, the rows of a side box after it are at most the pane's width and a pair
// row is exactly that, every other box row fills the pane too, and every row but
// the wide header keeps one cell short (D-59).
func TestWideBoxRowsFillThePane(t *testing.T) {
	s := mainTicketsSnap() // the box boundary of its 5-cell ids is 98
	for _, size := range [][2]int{{98, 40}, {100, 40}, {110, 37}, {140, 50}, {200, 24}} {
		frame := RenderView(s, View{Pane: "w8:p94"}, size[0], size[1], wideNow(), false)
		lines := strings.Split(frame, "\n")
		first, last := boxRange(t, frame)
		// The side rows: everything between the tickets box and the footer,
		// after the blank row above them. A lone box keeps its own width; a pair
		// row spans the pane.
		sideStart := last + 1
		if sideStart < len(lines)-1 && lines[sideStart] == "" {
			sideStart++
		}
		for i, line := range lines {
			n := Cells(line)
			boxRow := strings.HasPrefix(line, "│") || strings.HasPrefix(line, "╭") || strings.HasPrefix(line, "╰")
			switch {
			case i >= first && i <= last:
				if n != size[0] {
					t.Errorf("%dx%d: tickets box row %d is %d cells, want %d: %q", size[0], size[1], i, n, size[0], line)
				}
			case i >= sideStart && i < len(lines)-1:
				if n > size[0] {
					t.Errorf("%dx%d: side row %d is %d cells, want at most %d: %q", size[0], size[1], i, n, size[0], line)
				}
				if strings.Contains(line, "╮  ╭") && n != size[0] {
					t.Errorf("%dx%d: pair row %d is %d cells, want %d: %q", size[0], size[1], i, n, size[0], line)
				}
			case boxRow:
				if n != size[0] {
					t.Errorf("%dx%d: box row %d is %d cells, want %d: %q", size[0], size[1], i, n, size[0], line)
				}
			case i > 0 && n > size[0]-1:
				t.Errorf("%dx%d: row %d is %d cells, want at most %d: %q", size[0], size[1], i, n, size[0]-1, line)
			}
		}
	}
}

// TestWideFrameBelowBoxKeepsTodayBody: a wide frame whose title column would be
// under minTitle draws the narrow ticket card box, at 96 columns and at 80 with
// three-cell ids, and one cell wider it draws the tickets box. The needs-you box
// of T-4 stands above the card box at both widths; the 96x40 frame ends the body
// with the seats box after one blank, and at 80x24 the fit gives the gaps and the
// seats box up to keep the cards. The strips of the goldens carry the zero
// odd-output count of BL4d2. The name is the BL3 brief's, kept; from BL3c on the
// body below the boundary is the card box (D-716), not the grid.
func TestWideFrameBelowBoxKeepsTodayBody(t *testing.T) {
	s := frameSnapshot()
	tasks, _ := taskItems(s)
	if _, ok := ticketLayout(tasks, 96-4, frameNow()); ok {
		t.Fatalf("ticketLayout says the box fits at 96 columns")
	}
	if _, ok := ticketLayout(tasks, 97-4, frameNow()); !ok {
		t.Fatalf("ticketLayout says the box does not fit at 97 columns")
	}
	for _, c := range []struct {
		width  int
		height int
		want   []string
	}{
		{96, 40, []string{
			"ʕ•ᴥ•ʔ AnjiR! shop                                                         watchdog ○ off   14:05",
			// The strip carries the zero odd-output count of BL4d2.
			" NEEDS YOU 1    ▸ 2 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output",
			"",
			// The needs-you box of T-4 and the blank under it.
			"╭─ ! needs you ─ 1 stop ───────────────────────────────────────────────────────────────────────╮",
			"│ ■ T-4  fix the login                                                stopped at verify · 5m09 │",
			"│   next  anjir2 continue T-4  picks it up at verify      anjir2 close T-4  ends it            │",
			"╰──────────────────────────────────────────────────────────────────────────────────────────────╯",
			"",
			"╭─ tickets · 3 open ───────────────────────────────────────────────────────────────────────────╮",
			"│ ■ T-4   verify stopped                                                                  5m09 │",
			"│   fix the login                                                                              │",
			"│   write ✓ › test ✓ › review ✓ › verify ■ › land ·                                            │",
			"│ ▸ T-6   test                                                                            1m09 │",
			"│   add the board                                                                              │",
			"│   write ✓ › test ▸ › land ·                                                                  │",
			"│   now  code-writer · qwen                                                                    │",
			"│ ▸ T-7   write                                                                           0m29 │",
			"│   tidy the ledger notes and the board docs for the next release                              │",
			"│   write ▸ › test · › review · › land ·                                                       │",
			"│   now  code-writer · nemotron                                                                │",
			"╰──────────────────────────────────────────────────────────────────────────────────────────────╯",
			"",
			// The seats box the wide body ends with, at its own width.
			"╭─ seats ────────────────────────────────────────╮",
			"│ ? manager        claude              unknown   │",
			"│ ✗ architect      claude              gone      │",
			"│ ● code-writer    pi qwen             T-6 test  │",
			"│ ● code-writer    opencode nemotron   T-7 write │",
			"│ ○ code-reviewer  claude sonnet       idle      │",
			"╰────────────────────────────────────────────────╯",
			" ↑↓ select   enter details   esc back   q quit                                      board 96×40",
		}},
		{80, 24, frameFull80()},
	} {
		got := strings.Split(Render(s, c.width, c.height, frameNow(), false), "\n")
		if !slices.Equal(got, c.want) {
			t.Errorf("%dx%d: the frame below the box boundary changed\n got:\n%s\nwant:\n%s",
				c.width, c.height, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}
	lines := strings.Split(Render(s, 97, 40, frameNow(), false), "\n")
	if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "╭─ tickets") }) {
		t.Errorf("the frame at 97 columns draws no tickets box:\n%s", strings.Join(lines, "\n"))
	}
}

// frameFull80 is the frame of frameSnapshot at 80 by 24: below the box boundary
// the needs-you box of T-4 and the card box draw the open tasks. The strip
// carries the zero odd-output count of BL4d2.
func frameFull80() []string {
	return []string{
		"ʕ•ᴥ•ʔ AnjiR! shop                                         watchdog ○ off   14:05",
		" NEEDS YOU 1    ▸ 2 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output",
		"",
		// The needs-you box of T-4, with no blank under it: the fit gives the
		// gaps and the seats box up to keep the cards.
		"╭─ ! needs you ─ 1 stop ───────────────────────────────────────────────────────╮",
		"│ ■ T-4  fix the login                                stopped at verify · 5m09 │",
		"│   next  anjir2 continue T-4  picks it up at verify      anjir2 close T-4  e… │",
		"╰──────────────────────────────────────────────────────────────────────────────╯",
		"╭─ tickets · 3 open ───────────────────────────────────────────────────────────╮",
		"│ ■ T-4   verify stopped                                                  5m09 │",
		"│   fix the login                                                              │",
		"│   write ✓ › test ✓ › review ✓ › verify ■ › land ·                            │",
		"│ ▸ T-6   test                                                            1m09 │",
		"│   add the board                                                              │",
		"│   write ✓ › test ▸ › land ·                                                  │",
		"│   now  code-writer · qwen                                                    │",
		"│ ▸ T-7   write                                                           0m29 │",
		"│   tidy the ledger notes and the board docs for the next release              │",
		"│   write ▸ › test · › review · › land ·                                       │",
		"│   now  code-writer · nemotron                                                │",
		"╰──────────────────────────────────────────────────────────────────────────────╯",
		" ↑↓ select   enter details   esc back   q quit                      board 80×24",
	}
}
