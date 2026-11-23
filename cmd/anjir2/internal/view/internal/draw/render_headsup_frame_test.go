package draw

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// TestHeadsUpFrameMatchesMockup: the frames of the Busy board draw the mockup's
// heads-up rows in their own place, byte for byte. At 110 by 52 the frame is
// Busy L2 (the strip), Busy L4-L24 (the needs-you box, a blank, the heads-up
// box, a blank and the top of the tickets box). At 60 by 74 it is BusyNarrow L3
// (the narrow strip), BusyNarrow L5-L31 (the narrow needs box, a blank, the
// narrow heads-up box, a blank and the card box). The narrow frame draws the
// blank the brief's G8 asks for between the two boxes, which BusyNarrow itself
// leaves out.
func TestHeadsUpFrameMatchesMockup(t *testing.T) {
	wide := strings.Split(RenderView(headsUpBusySnap(), View{}, 110, 52, busyNow(), false), "\n")
	for _, tc := range []struct {
		name string
		row  int
		want []string
	}{
		{"Busy L2, the strip", 1, []string{
			" NEEDS YOU 3    ▸ 2 running   ↻ 1 applying   ◆ 1 ready   ? 1 open decision   ◎ 2 odd output",
		}},
		{"Busy L4-L24, the needs box", 3, busyNeedsGolden},
		{"the blank under the needs box", 17, []string{""}},
		{"Busy L18-L22, the heads-up box", 18, busyHeadsUpGolden},
		{"the blank under the heads-up box", 23, []string{""}},
	} {
		got := wide[tc.row : tc.row+len(tc.want)]
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s\n got:\n%s\nwant:\n%s", tc.name, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
		}
	}
	if next := wide[24]; !strings.HasPrefix(next, "╭─ tickets") {
		t.Errorf("the tickets box does not follow the heads-up box: line 24 is %q", next)
	}

	narrow := strings.Split(RenderView(headsUpBusySnap(), View{}, 60, 74, busyNow(), false), "\n")
	if got, want := narrow[2], " NEEDS YOU 3    ▸ 2 running   ↻ 1 applying   ◆ 1 ready"; got != want {
		t.Errorf("BusyNarrow L3, the strip\n got: %q\nwant: %q", got, want)
	}
	for _, tc := range []struct {
		name string
		row  int
		want []string
	}{
		{"BusyNarrow L5-L23, the needs box", 4, busyNarrowNeedsGolden},
		{"the blank under the needs box", 24, []string{""}},
		{"BusyNarrow L25-L31, the heads-up box", 25, busyNarrowHeadsUpGolden},
		{"the blank under the heads-up box", 32, []string{""}},
	} {
		got := narrow[tc.row : tc.row+len(tc.want)]
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s\n got:\n%s\nwant:\n%s", tc.name, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
		}
	}
	if next := narrow[33]; !strings.HasPrefix(next, "╭─ tickets") {
		t.Errorf("the card box does not follow the heads-up box: line 33 is %q", next)
	}
}

// TestOddCountInStrip: the strip's odd-output count is the number of ◎ rows the
// heads-up box draws, one case per source of them: none, one task odd, one seat
// odd, both. The wide strip draws the count at 0, dim; the narrow strip leaves a
// zero count out as it does every zero count. The coloured strip holds the plain
// strip's text with its styles removed (G10), and the count's style is
// ticketYellow above 0 and dim at 0.
func TestOddCountInStrip(t *testing.T) {
	working := func(o board.OddMark) board.Snapshot {
		return board.Snapshot{Repo: "/r/x", Groups: []board.Group{{Name: board.GroupWorking, Items: []board.Item{
			{ID: "T-1", Title: "a task", Status: "working", Odd: o},
		}}}}
	}
	seat := board.SeatOdd{Seat: "manager", Pane: "w8:p1", Kind: "O3", What: "frozen behind a timer", Outcome: "frozen screen: notice only"}
	idle := board.Snapshot{Repo: "/r/x", SeatOdd: []board.SeatOdd{seat}}
	both := working(board.OddMark{Pane: "w8:p1AC", Kind: "O2", What: "cycling screen"})
	both.SeatOdd = []board.SeatOdd{seat}

	for _, tc := range []struct {
		name string
		s    board.Snapshot
	}{
		{"no odd mark", working(board.OddMark{})},
		{"one task odd", working(board.OddMark{Pane: "w8:p1AC", Kind: "O2", What: "cycling screen"})},
		{"one seat odd", idle},
		{"a task odd and a seat odd", both},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oddRows := 0
			for _, r := range headsUpBox(tc.s, 110) {
				if strings.HasPrefix(plainText(r.parts), "│ ◎ ") {
					oddRows++
				}
			}
			wide := stripLine(tc.s, 1, 110, 40, busyNow())
			if want := fmt.Sprintf("   ◎ %d odd output", oddRows); !strings.HasSuffix(wide, want) {
				t.Errorf("wide strip does not end with %q: %q", want, wide)
			}
			narrow := stripLine(tc.s, 2, 60, 40, busyNow())
			if oddRows == 0 {
				if strings.Contains(narrow, "odd output") {
					t.Errorf("narrow strip draws the zero count: %q", narrow)
				}
			} else if want := fmt.Sprintf("   ◎ %d odd output", oddRows); !strings.HasSuffix(narrow, want) {
				t.Errorf("narrow strip does not end with %q: %q", want, narrow)
			}

			wantSGR := "\x1b[1;33m◎ " + fmt.Sprint(oddRows) + " odd output\x1b[0m"
			if oddRows == 0 {
				wantSGR = "\x1b[2m◎ 0 odd output\x1b[0m"
			}
			coloredWide := strings.Split(Render(tc.s, 110, 40, busyNow(), true), "\n")[1]
			if !strings.Contains(coloredWide, wantSGR) {
				t.Errorf("wide strip lacks %q: %q", wantSGR, coloredWide)
			}
			if got := sgrRE.ReplaceAllString(coloredWide, ""); got != wide {
				t.Errorf("coloured wide strip without its styles\n got: %q\nwant: %q", got, wide)
			}
			coloredNarrow := strings.Split(Render(tc.s, 60, 40, busyNow(), true), "\n")[2]
			if got := sgrRE.ReplaceAllString(coloredNarrow, ""); got != narrow {
				t.Errorf("coloured narrow strip without its styles\n got: %q\nwant: %q", got, narrow)
			}
		})
	}
}

// TestHeadsUpBoxNeverDropped: the heads-up rows stay whole in the body at every
// height and both widths, right after the needs-you rows with at most one blank
// between them, and a body that gave up a detail row of the tickets or card box
// leaves no gap row behind.
func TestHeadsUpBoxNeverDropped(t *testing.T) {
	s := headsUpBusySnap()
	tasks, _ := taskItems(s)
	for _, width := range []int{110, 60} {
		heads := plainBox(headsUpBox(s, width))
		needs := plainBox(needsBox(s, width, busyNow()))
		if len(heads) == 0 || len(needs) == 0 {
			t.Fatalf("width %d: the board draws %d heads-up rows and %d needs rows", width, len(heads), len(needs))
		}
		var detailRows []string
		if tb := ticketsBox(s, tasks, width, busyNow(), false); tb != nil {
			detailRows = dropTexts(tb)
		} else {
			detailRows = dropTexts(cardsBox(s, tasks, width, busyNow()))
		}
		for height := 8; height <= 74; height++ {
			room := BodyRoom(s, width, height)
			body := plainBox(bodyLines(s, width, busyNow(), isCompact(height), "", room))
			headsAt := rowSeqAt(body, heads)
			if headsAt < 0 {
				t.Fatalf("width %d, height %d (room %d): the body lacks the heads-up box\nbody:\n%s\nbox:\n%s",
					width, height, room, strings.Join(body, "\n"), strings.Join(heads, "\n"))
			}
			needsAt := rowSeqAt(body, needs)
			if needsAt < 0 {
				t.Fatalf("width %d, height %d (room %d): the body lacks the needs box", width, height, room)
			}
			between := body[needsAt+len(needs) : headsAt]
			if len(between) > 1 || (len(between) == 1 && between[0] != "") {
				t.Errorf("width %d, height %d (room %d): the rows between the boxes are %q, want at most one blank",
					width, height, room, between)
			}
			dropped := len(detailRows) - countEach(body, detailRows)
			if dropped > 0 && slices.Contains(body, "") {
				t.Errorf("width %d, height %d (room %d): %d detail rows dropped but a gap row is left\nbody:\n%s",
					width, height, room, dropped, strings.Join(body, "\n"))
			}
		}
	}
}

// TestHeadsUpOnIdleBoard: an idle board with a seat odd row draws the heads-up
// box right after the needs-you box at every width, including the idle branches
// where no tickets or card box stands. With an open decision too, the needs box
// comes first with one blank between the boxes in the wide layout and none in
// the narrow frame body.
func TestHeadsUpOnIdleBoard(t *testing.T) {
	seat := board.SeatOdd{Seat: "manager", Pane: "w8:p1", Kind: "O3", What: "frozen behind a timer", Outcome: "frozen screen: notice only"}
	s := idleSnapshot()
	s.SeatOdd = []board.SeatOdd{seat}

	for _, tc := range []struct {
		name          string
		width, height int
	}{
		{"110x30", 110, 30},
		{"80x24", 80, 24},
		{"60x30", 60, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := RenderView(s, View{}, tc.width, tc.height, frameNow(), false)
			for _, want := range []string{"╭─ heads-up", "◎ manager", "O3 frozen behind a timer"} {
				if !strings.Contains(out, want) {
					t.Errorf("the frame lacks %q:\n%s", want, out)
				}
			}
			if strings.Contains(out, "╭─ tickets") {
				t.Errorf("an idle board draws a tickets box:\n%s", out)
			}
		})
	}

	withDecision := s
	withDecision.Questions = []string{"D-9 pick the release name"}
	withDecision.Asked = []time.Time{frameNow().Add(-2 * time.Minute)}
	for _, tc := range []struct {
		name          string
		width, height int
		blank         bool
	}{
		{"110x30", 110, 30, true},
		{"80x24", 80, 24, true},
		{"60x30", 60, 30, false},
	} {
		t.Run("decision "+tc.name, func(t *testing.T) {
			lines := strings.Split(RenderView(withDecision, View{}, tc.width, tc.height, frameNow(), false), "\n")
			needsTop := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "╭─ ! needs you") })
			headsTop := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "╭─ heads-up") })
			if needsTop < 0 || headsTop < 0 {
				t.Fatalf("the needs box top %d or the heads-up box top %d is missing:\n%s",
					needsTop, headsTop, strings.Join(lines, "\n"))
			}
			needsBottom := slices.IndexFunc(lines[needsTop:], func(l string) bool { return strings.HasPrefix(l, "╰") })
			if needsBottom < 0 {
				t.Fatalf("the needs box has no bottom border:\n%s", strings.Join(lines, "\n"))
			}
			needsBottom += needsTop
			if needsBottom >= headsTop {
				t.Errorf("the needs box bottom is at %d and the heads-up box top at %d, want the needs box above it",
					needsBottom, headsTop)
			}
			between := lines[needsBottom+1 : headsTop]
			if tc.blank {
				if len(between) != 1 || between[0] != "" {
					t.Errorf("the rows between the boxes are %q, want one blank", between)
				}
			} else if len(between) != 0 {
				t.Errorf("the rows between the boxes are %q, want none", between)
			}
		})
	}
}
