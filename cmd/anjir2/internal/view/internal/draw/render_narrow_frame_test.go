package draw

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// narrowFrameLines is the plain lines of one frame of s.
func narrowFrameLines(s board.Snapshot, width, height int, now time.Time) []string {
	return strings.Split(Render(s, width, height, now, false), "\n")
}

// TestNarrowFrameSkeleton: a narrow frame is the two header lines, the narrow
// count strip, the blank line under the strip in the full layout, the body and the
// narrow footer. Line 0 takes the pane's last cell, like the wide header; every
// other line stays one cell short, but a row of the card box takes the pane's last
// cell too.
func TestNarrowFrameSkeleton(t *testing.T) {
	s, now := frameSnapshot(), frameNow()
	for _, tc := range []struct{ width, height int }{{60, 40}, {60, 14}, {40, 30}} {
		w, h := tc.width, tc.height
		compact := isCompact(h)
		room := BodyRoom(s, w, h)
		var want []string
		for _, r := range narrowHeaderRows(s, w, now) {
			want = append(want, plainRow(r))
		}
		want = append(want, plainText(narrowStripParts(s, LineWidth(w))))
		if !compact {
			want = append(want, "")
		}
		for i, r := range bodyLines(s, w, now, compact, "", room) {
			if i >= room {
				break
			}
			lineWidth := LineWidth(w)
			if r.full {
				lineWidth = w
			}
			want = append(want, fit(r.parts, lineWidth, false))
		}
		want = append(want, plainText(narrowFooterParts(w, h)))

		got := narrowFrameLines(s, w, h, now)
		if !slices.Equal(got, want) {
			t.Errorf("%dx%d frame\n got:\n%s\nwant:\n%s", w, h, strings.Join(got, "\n"), strings.Join(want, "\n"))
			continue
		}
		if n := Cells(got[0]); n != w {
			t.Errorf("%dx%d: line 0 is %d cells, want the pane's %d", w, h, n, w)
		}
		for i, line := range got[1:] {
			limit := LineWidth(w)
			if narrowCardBoxLine(line) {
				limit = w
			}
			if n := Cells(line); n > limit {
				t.Errorf("%dx%d: line %d is %d cells, want at most %d: %q", w, h, i+1, n, limit, line)
			}
		}
	}
}

// narrowCardBoxLine reports whether a line is a row of a box: its border or its
// content. Such a row fills the pane's width, in a narrow frame too.
func narrowCardBoxLine(line string) bool {
	return strings.HasPrefix(line, "│") || strings.HasPrefix(line, "╭") || strings.HasPrefix(line, "╰")
}

// TestNarrowFrameHasNoOldRows: no narrow frame draws the rows the narrow layout
// gave up: the seat strip, the landed line, the ledger line and the watchdog
// line. The last line is the narrow footer, line 0 takes at most the pane's last
// cell and every other line at most LineWidth's, one cell short of the pane,
// but a row of a box may take the pane's last cell (at width 2 the box's top is
// "╭╮", so the rule names "╭" rather than "╭─").
func TestNarrowFrameHasNoOldRows(t *testing.T) {
	s, now := frameSnapshot(), frameNow()
	old := []string{"seats", "landed", "closed", "ledger", "watchdog: "}
	for w := 1; w <= narrowWidth; w++ {
		for h := 3; h <= 50; h++ {
			lines := narrowFrameLines(s, w, h, now)
			for _, line := range lines {
				for _, prefix := range old {
					if strings.HasPrefix(line, prefix) {
						t.Fatalf("%dx%d: the frame draws the old row %q: %q", w, h, prefix, line)
					}
				}
			}
			if want := fit(narrowFooterParts(w, h), LineWidth(w), false); lines[len(lines)-1] != want {
				t.Errorf("%dx%d: the last line = %q, want the narrow footer %q", w, h, lines[len(lines)-1], want)
			}
			if n := Cells(lines[0]); n > w {
				t.Errorf("%dx%d: line 0 is %d cells, want at most %d: %q", w, h, n, w, lines[0])
			}
			for i, line := range lines[1:] {
				limit := LineWidth(w)
				if narrowCardBoxLine(line) {
					limit = w
				}
				if n := Cells(line); n > limit {
					t.Errorf("%dx%d: line %d is %d cells, want at most %d: %q", w, h, i+1, n, limit, line)
				}
			}
		}
	}
}

// TestNarrowShortFrameKeepsTheStrip: a narrow frame with room for two fixed rows
// keeps header line 1 and the strip; a third row brings header line 2 back
// between them. The strip gives up before header line 2, but the read error
// keeps its rank above the strip.
func TestNarrowShortFrameKeepsTheStrip(t *testing.T) {
	s, now := frameSnapshot(), frameNow()
	head := narrowHeaderRows(s, 60, now)
	strip := plainText(narrowStripParts(s, LineWidth(60)))
	footer := func(h int) string { return plainText(narrowFooterParts(60, h)) }

	if got, want := narrowFrameLines(s, 60, 3, now), []string{plainRow(head[0]), strip, footer(3)}; !slices.Equal(got, want) {
		t.Errorf("60x3 frame\n got: %q\nwant: %q", got, want)
	}
	if got, want := narrowFrameLines(s, 60, 4, now), []string{plainRow(head[0]), plainRow(head[1]), strip, footer(4)}; !slices.Equal(got, want) {
		t.Errorf("60x4 frame\n got: %q\nwant: %q", got, want)
	}

	s.Err = "database is locked"
	if got, want := narrowFrameLines(s, 60, 4, now), []string{plainRow(head[0]), "error: database is locked", strip, footer(4)}; !slices.Equal(got, want) {
		t.Errorf("60x4 frame with a read error\n got: %q\nwant: %q", got, want)
	}
}

// TestNarrowBodyRoom: a narrow frame's body room is the wide rule: the height
// less the footer, the two header lines, the strip and, in the full layout, the
// blank line under it. The team, the watchdog line and the landed tasks change
// nothing; a read error and the empty-board message each cost a row; a frame
// too short for its fixed rows has no room.
func TestNarrowBodyRoom(t *testing.T) {
	fix := frameSnapshot()
	noTeam := fix
	noTeam.Team = nil
	noWatchdog := fix
	noWatchdog.Watchdog = watchdogstate.Watchdog{}
	noDone := fix
	noDone.Groups = slices.Clone(fix.Groups)
	noDone.Groups[2].Items, noDone.Groups[3].Items = nil, nil
	errFix := fix
	errFix.Err = "database is locked"
	empty := fix
	empty.Empty = true

	for _, width := range []int{40, 60} {
		for _, h := range []int{40, 14} {
			want := h - 1 - 2 - 1
			if !isCompact(h) {
				want--
			}
			for _, tc := range []struct {
				name string
				s    board.Snapshot
				want int
			}{
				{"the frame's board", fix, want},
				{"without the team", noTeam, want},
				{"without the watchdog line", noWatchdog, want},
				{"without finished tasks", noDone, want},
				{"with a read error", errFix, want - 1},
				{"with an empty board", empty, want - 1},
			} {
				if got := BodyRoom(tc.s, width, h); got != tc.want {
					t.Errorf("%dx%d %s: BodyRoom = %d, want %d", width, h, tc.name, got, tc.want)
				}
			}
		}
	}
	if got := BodyRoom(fix, 60, 3); got != 0 {
		t.Errorf("BodyRoom(60, 3) = %d, want 0", got)
	}
}

// TestNarrowTicketsFrameMatchesMockup: the narrow frames of the D-628 mockup, at
// the size each footer names. The two header lines, the count strip and the
// footer are the skeleton goldens of the BL3 brief, the first header line with
// the logo's "AnjiR! " after the bear (D-846, D-57); the body is the card box of
// the Main frame's two tasks and of the Busy frame's six, byte for byte. header
// row: icon form, D-1195 replaces the D-628 mockup's words.
func TestNarrowTicketsFrameMatchesMockup(t *testing.T) {
	main := withSync(mainTicketsSnap())
	main.LandedToday = 7
	busy := withClean(busyCardSnap())
	busy.Questions = []string{"D-614 pick the board font"}
	for _, tc := range []struct {
		name          string
		s             board.Snapshot
		now           time.Time
		width, height int
		head          []string
		strip         string
		cards         []string
		footer        string
	}{
		{
			"Narrow", main, wideNow(), 60, 44,
			[]string{
				"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306                   05:41",
				"✓ test  🐕 ●  💾 32G",
			},
			" NEEDS YOU 1    ▸ 1 running   ✓ 7 today",
			mainCardsGolden,
			" ↑↓ select  enter details  h history  q quit          60×44",
		},
		{
			"BusyNarrow", busy, busyNow(), 60, 74,
			[]string{
				"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 9075d2b                   04:10",
				"✓ test  🐕 ●  💾 32G",
			},
			" NEEDS YOU 3    ▸ 2 running   ↻ 1 applying   ◆ 1 ready",
			busyCardsGolden,
			" ↑↓ select  enter details  h history  q quit          60×74",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines := narrowFrameLines(tc.s, tc.width, tc.height, tc.now)
			if got := lines[:2]; !slices.Equal(got, tc.head) {
				t.Errorf("header lines\n got: %q\nwant: %q", got, tc.head)
			}
			if got := lines[2]; got != tc.strip {
				t.Errorf("strip = %q, want %q", got, tc.strip)
			}
			first := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "╭─ tickets") })
			last := -1
			if first >= 0 {
				if i := slices.IndexFunc(lines[first+1:], func(l string) bool { return strings.HasPrefix(l, "╰") }); i >= 0 {
					last = first + 1 + i
				}
			}
			if last < 0 {
				t.Fatalf("no card box:\n%s", strings.Join(lines, "\n"))
			}
			if got := lines[first : last+1]; !slices.Equal(got, tc.cards) {
				t.Errorf("card box\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.cards, "\n"))
			}
			if got := lines[len(lines)-1]; got != tc.footer {
				t.Errorf("footer = %q, want %q", got, tc.footer)
			}
		})
	}
}

// TestNarrowCardsSelection: Up and Down walk the narrow card box's tasks; a plain
// frame marks the selected head row with ">" after its glyph and changes no other
// cell; with colours the content of that row, between the borders, is reversed,
// and the frame without its styles is the unselected plain frame.
func TestNarrowCardsSelection(t *testing.T) {
	s := frameSnapshot()
	for _, height := range []int{40, 14} {
		room := BodyRoom(s, 60, height)
		v := View{}.Place(s, 60, height)
		if v.Selected != "T-4" {
			t.Fatalf("60x%d: Place selects %q, want the first card T-4", height, v.Selected)
		}
		var seen []string
		for range 3 {
			seen = append(seen, v.Selected)
			v, _ = v.Apply(term.KeyDown, s, room)
		}
		if want := []string{"T-4", "T-6", "T-7"}; !slices.Equal(seen, want) {
			t.Errorf("60x%d: Down walk %v, want %v", height, seen, want)
		}
		if got := v.Selected; got != "T-7" {
			t.Errorf("60x%d: Down stops at the last card: selected %q, want T-7", height, got)
		}
		for range 2 {
			v, _ = v.Apply(term.KeyUp, s, room)
		}
		if got := v.Selected; got != "T-4" {
			t.Errorf("60x%d: Up from the last card selects %q, want T-4", height, got)
		}

		for _, tc := range []struct{ sel, want string }{
			{"T-4", "■>T-4"},
			{"T-6", "▸>T-6"},
			{"T-7", "▸>T-7"},
		} {
			// At 60x14 the body is the needs-you box of T-4 (six rows) over the
			// card box, and the room shows ten rows: the selection scrolls the
			// body to its own Top, 0 for T-4, 3 for T-6 and 7 for T-7, so the
			// unselected frame is drawn at that Top.
			top := 0
			if height == 14 {
				switch tc.sel {
				case "T-6":
					top = 3
				case "T-7":
					top = 7
				}
			}
			unmarked := RenderView(s, View{Top: top}, 60, height, frameNow(), false)
			plain := RenderView(s, View{Selected: tc.sel, Top: top}, 60, height, frameNow(), false)
			got, want := strings.Split(plain, "\n"), strings.Split(unmarked, "\n")
			if len(got) != len(want) {
				t.Fatalf("60x%d %s: %d lines, want %d", height, tc.sel, len(got), len(want))
			}
			changed := 0
			for i := range got {
				if got[i] == want[i] {
					continue
				}
				changed++
				if !strings.Contains(got[i], tc.want) {
					t.Errorf("60x%d %s: the changed row is not the selected head row: %q", height, tc.sel, got[i])
				}
			}
			if changed != 1 {
				t.Errorf("60x%d %s: %d rows differ from the unselected frame, want 1", height, tc.sel, changed)
			}
			marked := 0
			for _, line := range got {
				if strings.Contains(line, ">") {
					marked++
				}
			}
			if marked != 1 {
				t.Errorf("60x%d %s: %d marked rows, want 1:\n%s", height, tc.sel, marked, plain)
			}
			if rep := strings.Replace(plain, ">", " ", 1); rep != unmarked {
				t.Errorf("60x%d %s: the plain mark changes another cell\n got:\n%s\nwant:\n%s", height, tc.sel, rep, unmarked)
			}

			colored := RenderView(s, View{Selected: tc.sel}, 60, height, frameNow(), true)
			if stripped := sgrRE.ReplaceAllString(colored, ""); stripped != unmarked {
				t.Errorf("60x%d %s: the colours of the selection change the text\n got:\n%s\nwant:\n%s", height, tc.sel, stripped, unmarked)
			}
			reversed := 0
			for _, line := range strings.Split(colored, "\n") {
				if !strings.Contains(line, reverseSGR) {
					continue
				}
				reversed++
				if !strings.HasPrefix(line, dim+"│ "+reset) || !strings.HasSuffix(line, dim+" │"+reset) {
					t.Errorf("60x%d %s: the selected row reverses its border: %q", height, tc.sel, line)
				}
				if n := utf8.RuneCountInString(sgrRE.ReplaceAllString(line, "")); n != 60 {
					t.Errorf("60x%d %s: reversed row of %d runes, want the pane's 60", height, tc.sel, n)
				}
			}
			if reversed != 1 {
				t.Errorf("60x%d %s: %d reversed rows, want 1", height, tc.sel, reversed)
			}
		}
	}
}

// TestNarrowIdleKeepsTodayBody: an idle narrow frame that is not quiet (here a
// seat wait) keeps today's body (Q2 b): the needs-you box with the wait, then the
// dim by-name rows of the last finished tasks, and no card box. The narrow body
// of an idle frame is frameBody plus fitCompact, unchanged by BL3e2.
func TestNarrowIdleKeepsTodayBody(t *testing.T) {
	s := waitingIdle(idleSnapshot())
	for _, tc := range []struct {
		height int
		want   []string
	}{
		{40, []string{
			"ʕ•ᴥ•ʔ AnjiR! shop                                      14:05",
			"🐕 ●",
			" NEEDS YOU 1 ",
			"",
			"╭─ ! needs you ─ 1 dialog ─────────────────────────────────╮",
			"│ ! manager waits for the user (dialog open)               │",
			"╰──────────────────────────────────────────────────────────╯",
			"T-4 ✓ land  fourth                                   10m00s",
			"T-3 ✗ test  third                                    10m00s",
			"T-2 ✓ land  second                                   10m00s",
			" ↑↓ select  enter details  h history  q quit          60×40",
		}},
		{14, []string{
			"ʕ•ᴥ•ʔ AnjiR! shop                                      14:05",
			"🐕 ●",
			" NEEDS YOU 1 ",
			"╭─ ! needs you ─ 1 dialog ─────────────────────────────────╮",
			"│ ! manager waits for the user (dialog open)               │",
			"╰──────────────────────────────────────────────────────────╯",
			"T-4 ✓ land  fourth                                   10m00s",
			"T-3 ✗ test  third                                    10m00s",
			"T-2 ✓ land  second                                   10m00s",
			" ↑↓ select  enter details  h history  q quit          60×14",
		}},
	} {
		if got := narrowFrameLines(s, 60, tc.height, frameNow()); !slices.Equal(got, tc.want) {
			t.Errorf("idle frame 60x%d changed\n got:\n%s\nwant:\n%s",
				tc.height, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
		}
	}
}

// TestNarrowCardsFitDropsDetailRowsFirst: a narrow frame too short for its cards
// gives up the detail rows of the lowest task ids first and never a border, a
// head, a title or a track row (n-fit), and its needs-you box of T-566 and T-565
// and its heads-up box of the ready T-567 stay whole above them. The gaps go
// before any detail row, the one above the card box first and then the one above
// the heads-up box. The detail order is the fit order: T-562's land row, then
// T-567's ready row, T-569's now row and T-570's now row. The frame is never
// taller than its height.
func TestNarrowCardsFitDropsDetailRowsFirst(t *testing.T) {
	s, now := busyCardSnap(), busyNow()
	tasks, _ := taskItems(s)
	box := cardsBox(s, tasks, 60, now)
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
	needs := plainBox(needsBox(s, 60, now))
	// The ready task T-567 draws the heads-up box between the needs box and
	// the card box (BL4d2).
	heads := plainBox(headsUpBox(s, 60))
	if len(heads) == 0 {
		t.Fatalf("the busy board draws no heads-up box")
	}
	for height := 12; height <= 40; height++ {
		room := BodyRoom(s, 60, height)
		body := bodyLines(s, 60, now, isCompact(height), "", room)
		// The fit gives up the gaps from the bottom up before any detail row:
		// the gap above the card box first, then the gap above the heads-up
		// box. What fits then keeps the most details: the highest ids stay.
		gapCards, gapHeads, drop := true, true, 0
		for {
			total := len(needs) + len(heads) + len(box) - drop
			if gapHeads {
				total++
			}
			if gapCards {
				total++
			}
			if total <= room || (!gapCards && !gapHeads && drop == len(details)) {
				break
			}
			switch {
			case gapCards:
				gapCards = false
			case gapHeads:
				gapHeads = false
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
		got := make([]string, 0, len(body))
		for _, r := range body {
			got = append(got, plainText(r.parts))
		}
		if !slices.Equal(got, want) {
			t.Errorf("height %d (room %d): the body is not the needs box over the card box less %d detail rows\n got:\n%s\nwant:\n%s",
				height, room, drop, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if n := len(narrowFrameLines(s, 60, height, now)); n > height {
			t.Errorf("height %d: the frame is %d lines", height, n)
		}
	}
}

// TestNarrowRowsFillThePane: a row of the card box is exactly the pane's width at
// a narrow size, the header line too, and every other row stays one cell short.
func TestNarrowRowsFillThePane(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    board.Snapshot
	}{
		{"frame", frameSnapshot()},
		{"wide titles", wideTitleSnapshot()},
	} {
		for _, width := range []int{12, 40, 60} {
			for _, height := range []int{20, 40} {
				lines := narrowFrameLines(tc.s, width, height, frameNow())
				if n := Cells(lines[0]); n != width {
					t.Errorf("%s %dx%d: line 0 is %d cells, want the pane's %d", tc.name, width, height, n, width)
				}
				for i, line := range lines[1:] {
					n := Cells(line)
					if narrowCardBoxLine(line) {
						if n != width {
							t.Errorf("%s %dx%d: box row %d is %d cells, want %d: %q", tc.name, width, height, i+1, n, width, line)
						}
						continue
					}
					if n > width-1 {
						t.Errorf("%s %dx%d: line %d is %d cells, want at most %d: %q", tc.name, width, height, i+1, n, width-1, line)
					}
				}
			}
		}
	}
}
