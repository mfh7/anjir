package draw

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// sidesPairRows is the seats row, two blanks and the providers row, as
// TestSidePairMatchesMockup pairs them at 110 cells, the shorter box padded
// with blank rows.
func sidesPairRows(seats, providers []string) []string {
	out := make([]string, max(len(seats), len(providers)))
	for i := range out {
		out[i] = goldenRowOrBlank(seats, i) + "  " + goldenRowOrBlank(providers, i)
	}
	return out
}

// TestSidesFrameMatchesMockup: a wide frame draws the seats box and the
// providers box as one pair above the footer, at the pane's last cell, one blank
// row above it. Main and Busy draw the board's tickets box above that blank; the
// idle frame has no tickets box, and its pair follows the now box.
// The goldens are the boxes' own, with the Off providers rows for the two boards
// that carry off hours.
func TestSidesFrameMatchesMockup(t *testing.T) {
	cases := []struct {
		name      string
		snap      board.Snapshot
		now       time.Time
		height    int
		box       bool
		seats     []string
		providers []string
	}{
		{"Main", sidesMainSnap(), wideNow(), 37, true, mainSeatsGolden, mainProvidersOffGolden},
		{"Busy", sidesBusySnap(), busyNow(), 52, true, busySeatsGolden, busyProvidersGolden},
		{"Idle", sidesIdleSnap(), providersIdleNow(), 26, false, idleSeatsGolden, idleProvidersOffGolden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			frame := RenderView(tc.snap, View{}, 110, tc.height, tc.now, false)
			lines := strings.Split(frame, "\n")
			pair := sidesPairRows(tc.seats, tc.providers)
			first := slices.Index(lines, pair[0])
			if first < 0 || first+len(pair) > len(lines) {
				t.Fatalf("the frame draws no seats and providers pair:\n%s", frame)
			}
			if got := lines[first : first+len(pair)]; !slices.Equal(got, pair) {
				t.Errorf("the pair rows differ\n got:\n%s\nwant:\n%s",
					strings.Join(got, "\n"), strings.Join(pair, "\n"))
			}
			for i, row := range pair {
				if n := Cells(row); n != 110 {
					t.Errorf("pair row %d is %d cells, want 110: %q", i, n, row)
				}
			}
			if first == 0 || lines[first-1] != "" {
				t.Errorf("line %d above the pair is not a blank row: %q", first-1, lines[first-1])
			}
			if last := first + len(pair); last != len(lines)-1 {
				t.Errorf("the footer does not follow the pair: it ends at line %d of %d", last, len(lines))
			}
			if !tc.box {
				if lines[2] != "" || !slices.Equal(lines[3:first-1], nowQuietGolden) {
					t.Errorf("the idle pair does not follow the now box under the blank line:\n%s", frame)
				}
				if strings.Contains(frame, "╭─ tickets") {
					t.Errorf("the idle frame draws a tickets box:\n%s", frame)
				}
				return
			}
			// The rows above the blank are the board's tickets box, unchanged.
			tasks, _ := taskItems(tc.snap)
			box := plainBox(ticketsBox(tc.snap, tasks, 110, tc.now, false))
			start := first - 1 - len(box)
			if start < 0 {
				t.Fatalf("the frame has no room for the %d-row tickets box above line %d", len(box), first)
			}
			if got := lines[start : first-1]; !slices.Equal(got, box) {
				t.Errorf("the tickets box above the pair differs\n got:\n%s\nwant:\n%s",
					strings.Join(got, "\n"), strings.Join(box, "\n"))
			}
		})
	}
}

// TestSidesFrameFitOrder: the pair is the body's last section, so the fit gives
// up the two body gaps before any of its rows, then the seats box with the
// providers half, then a tickets-box detail row. The strip, the blank under it,
// the needs box, the tickets box's title rows and the footer are present at
// every height.
func TestSidesFrameFitOrder(t *testing.T) {
	// The Main board with a providers box as tall as its seats box
	// (sidesEvenSnap): the heights below are the mockup frame's, whose two
	// halves are six rows each.
	s, now := sidesEvenSnap(), wideNow()
	pair := sidesPairRows(mainSeatsGolden, plainBox(providersBox(s, 54, true, true, now)))
	tasks, _ := taskItems(s)
	needs := plainBox(needsBox(s, 110, now))
	boxRows := ticketsBox(s, tasks, 110, now, false)
	box := plainBox(boxRows)
	var details []string
	for _, r := range boxRows {
		if r.drop == dropJoinRow {
			details = append(details, plainText(r.parts))
		}
	}
	if len(details) == 0 {
		t.Fatalf("the Main board's tickets box has no detail row")
	}

	full := strings.Split(RenderView(s, View{}, 110, 37, now, false), "\n")
	if len(full) != 29 {
		t.Fatalf("the whole frame is %d lines, want the 29 the mockup's frame takes", len(full))
	}
	// The whole frame but its footer: the header, the count strip, the blank
	// under it, the needs-you box, one blank, the tickets box, one blank, the
	// pair.
	want := []string{full[0], full[1], ""}
	want = append(want, needs...)
	want = append(want, "")
	want = append(want, box...)
	want = append(want, "")
	want = append(want, pair...)

	for height := 29; height >= 18; height-- {
		lines := strings.Split(RenderView(s, View{}, 110, height, now, false), "\n")
		if len(lines) > height {
			t.Errorf("height %d: %d lines", height, len(lines))
		}
		if height == 29 && (len(lines) != len(want)+1 || !slices.Equal(lines[:len(want)], want)) {
			t.Errorf("the whole frame\n got:\n%s\nwant:\n%s",
				strings.Join(lines, "\n"), strings.Join(append(slices.Clone(want), "..."), "\n"))
		}
		if last := lines[len(lines)-1]; !strings.HasPrefix(last, " ↑↓ select") ||
			!strings.HasSuffix(last, fmt.Sprintf("board 110×%d", height)) {
			t.Errorf("height %d: the last line is not the footer: %q", height, last)
		}
		count := func(rows []string) int {
			n := 0
			for _, row := range rows {
				if slices.Contains(lines, row) {
					n++
				}
			}
			return n
		}
		for _, row := range slices.Concat(needs, box[:2]) {
			if !slices.Contains(lines, row) {
				t.Errorf("height %d: the needs box or the tickets box lost a row: %q", height, row)
			}
		}
		gaps, pairRows, seatsRows, detailRows := 0, count(pair), count(mainSeatsGolden), count(details)
		for _, line := range lines[3 : len(lines)-1] {
			if line == "" {
				gaps++
			}
		}
		// A frame that gives up any row of the pair has given up both gaps
		// already.
		if pairRows < len(pair) && gaps != 0 {
			t.Errorf("height %d: %d of the pair's %d rows and %d body gaps",
				height, pairRows, len(pair), gaps)
		}
		// The pair goes before any detail row of the tickets box.
		if detailRows < len(details) && (pairRows > 0 || seatsRows > 0) {
			t.Errorf("height %d: %d of %d detail rows and side rows left (%d pair, %d seats)",
				height, detailRows, len(details), pairRows, seatsRows)
		}
		if height == 27 && (pairRows != len(pair) || gaps != 0) {
			t.Errorf("height 27: %d pair rows and %d gaps, want the whole pair and no gap",
				pairRows, gaps)
		}
		if height == 26 && (pairRows != 0 || seatsRows != 0) {
			t.Errorf("height 26: %d pair rows and %d seats rows, want no side row",
				pairRows, seatsRows)
		}
	}
}

// TestNarrowSidesFrameMatchesMockup: a non-idle narrow frame draws the seats
// box and, right under it, the providers box, at the pane's 60 cells, one
// blank row above the seats box and the footer right below the providers box
// (BL5e2). The goldens are the boxes' own narrow ones.
func TestNarrowSidesFrameMatchesMockup(t *testing.T) {
	cases := []struct {
		name      string
		snap      board.Snapshot
		now       time.Time
		height    int
		seats     []string
		providers []string
	}{
		{"Main", sidesMainSnap(), wideNow(), 44, narrowSeatsGolden, narrowProvidersGolden},
		{"Busy", sidesBusySnap(), busyNow(), 74, busyNarrowSeatsGolden, busyNarrowProvidersGolden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			frame := RenderView(tc.snap, View{}, 60, tc.height, tc.now, false)
			lines := strings.Split(frame, "\n")
			stack := slices.Concat(tc.seats, tc.providers)
			first := slices.Index(lines, stack[0])
			if first < 0 || first+len(stack) > len(lines) {
				t.Fatalf("the frame draws no seats box:\n%s", frame)
			}
			if got := lines[first : first+len(stack)]; !slices.Equal(got, stack) {
				t.Errorf("the seats and providers rows differ\n got:\n%s\nwant:\n%s",
					strings.Join(got, "\n"), strings.Join(stack, "\n"))
			}
			for i, row := range stack {
				if n := Cells(row); n != 60 {
					t.Errorf("box row %d is %d cells, want 60: %q", i, n, row)
				}
			}
			if first == 0 || lines[first-1] != "" {
				t.Errorf("line %d above the seats box is not a blank row: %q", first-1, lines[first-1])
			}
			if last := first + len(stack); last != len(lines)-1 {
				t.Errorf("the footer does not follow the providers box: it ends at line %d of %d", last, len(lines))
			}
		})
	}
}

// TestNarrowSidesFitOrder: the stacked boxes are a narrow body's last two
// sections, so the fit gives up the body gaps first, then the providers box
// whole, then the seats box whole, and only then a detail row of the card box.
// The needs box, the card box's other rows and the footer stay at every height
// down to the pane's floor of 23 rows.
func TestNarrowSidesFitOrder(t *testing.T) {
	s, now := sidesMainSnap(), wideNow()
	tasks, _ := taskItems(s)
	needs := plainBox(needsBox(s, 60, now))
	var cards, details []string
	for _, r := range cardsBox(s, tasks, 60, now) {
		if r.drop == dropJoinRow {
			details = append(details, plainText(r.parts))
		} else {
			cards = append(cards, plainText(r.parts))
		}
	}
	if len(details) == 0 {
		t.Fatalf("the Main board's card box has no detail row")
	}
	for height := 40; height >= 23; height-- {
		lines := strings.Split(RenderView(s, View{}, 60, height, now, false), "\n")
		if len(lines) > height {
			t.Errorf("height %d: %d lines", height, len(lines))
		}
		if last := lines[len(lines)-1]; !strings.HasSuffix(last, fmt.Sprintf("60×%d", height)) {
			t.Errorf("height %d: the last line is not the footer: %q", height, last)
		}
		for _, row := range slices.Concat(needs, cards) {
			if !slices.Contains(lines, row) {
				t.Errorf("height %d: the needs box or the card box lost a row: %q", height, row)
			}
		}
		// The two titles say whether a box is drawn: each box is kept or
		// dropped whole.
		hasSeats := slices.Contains(lines, narrowSeatsGolden[0])
		hasProviders := slices.Contains(lines, narrowProvidersGolden[0])
		detailRows := 0
		for _, row := range details {
			if slices.Contains(lines, row) {
				detailRows++
			}
		}
		// The body gaps are the blank rows under the fixed blank at line 3.
		gaps := 0
		for _, line := range lines[4 : len(lines)-1] {
			if line == "" {
				gaps++
			}
		}
		if hasProviders && !hasSeats {
			t.Errorf("height %d: the providers box without the seats box", height)
		}
		if !hasProviders && gaps != 0 {
			t.Errorf("height %d: the providers box is gone, %d body gaps left", height, gaps)
		}
		if detailRows < len(details) && (hasSeats || hasProviders) {
			t.Errorf("height %d: %d of %d detail rows with a side box left", height, detailRows, len(details))
		}
		want := map[int][2]bool{40: {true, true}, 39: {true, true}, 38: {true, false}, 31: {true, false}, 30: {false, false}}
		if w, ok := want[height]; ok && (hasSeats != w[0] || hasProviders != w[1]) {
			t.Errorf("height %d: seats %v, providers %v, want %v, %v", height, hasSeats, hasProviders, w[0], w[1])
		}
		if height == 25 && detailRows != len(details) {
			t.Errorf("height 25: %d of %d detail rows, want all", detailRows, len(details))
		}
	}
}

// TestIdleNarrowHasNoSides: an idle narrow frame that is not quiet keeps
// today's body and draws neither the seats box nor the providers box, though
// the same board draws both in a wide frame.
func TestIdleNarrowHasNoSides(t *testing.T) {
	s, now := waitingIdle(sidesIdleSnap()), providersIdleNow()
	wide := RenderView(s, View{}, 110, 26, now, false)
	narrow := RenderView(s, View{}, 60, 44, now, false)
	for _, title := range []string{"╭─ seats", "╭─ providers"} {
		if !strings.Contains(wide, title) {
			t.Fatalf("the wide idle frame draws no %q box:\n%s", title, wide)
		}
		if strings.Contains(narrow, title) {
			t.Errorf("the narrow idle frame draws a %q box:\n%s", title, narrow)
		}
	}
}
