package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// withLandings is s with the landings, relaunches and today count of l.
func withLandings(s, l board.Snapshot) board.Snapshot {
	s.Landed, s.Relaunched, s.LandedToday = l.Landed, l.Relaunched, l.LandedToday
	return s
}

// TestLandedFrameMatchesMockup: a non-idle frame draws the landed box as its
// last box, right above the footer, at the pane's width. In a wide frame a
// blank row stands between the side pair and the landed box; in a narrow one
// the box follows the providers box with no blank, as the approved frames
// draw them (Main, Busy, Narrow, BusyNarrow).
func TestLandedFrameMatchesMockup(t *testing.T) {
	cases := []struct {
		name   string
		snap   board.Snapshot
		now    time.Time
		width  int
		height int
		golden []string
	}{
		{"Main", withLandings(sidesMainSnap(), landedMainSnap()), wideNow(), 110, 60, landedMainGolden},
		{"Busy", withLandings(sidesBusySnap(), landedBusySnap()), busyNow(), 110, 90, landedBusyGolden},
		{"Narrow", withLandings(sidesMainSnap(), landedMainSnap()), wideNow(), 60, 60, landedNarrowGolden},
		{"BusyNarrow", withLandings(sidesBusySnap(), landedBusySnap()), busyNow(), 60, 90, landedBusyNarrowGolden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			frame := RenderView(tc.snap, View{}, tc.width, tc.height, tc.now, false)
			lines := strings.Split(frame, "\n")
			first := slices.Index(lines, tc.golden[0])
			if first < 0 || first+len(tc.golden) > len(lines) {
				t.Fatalf("the frame draws no landed box:\n%s", frame)
			}
			if got := lines[first : first+len(tc.golden)]; !slices.Equal(got, tc.golden) {
				t.Errorf("the landed rows differ\n got:\n%s\nwant:\n%s",
					strings.Join(got, "\n"), strings.Join(tc.golden, "\n"))
			}
			if last := first + len(tc.golden); last != len(lines)-1 {
				t.Errorf("the footer does not follow the landed box: it ends at line %d of %d", last, len(lines))
			}
			above := first - 1
			if tc.width >= wideWidth {
				if lines[above] != "" {
					t.Errorf("line %d above the wide landed box is not a blank row: %q", above, lines[above])
				}
				above--
			}
			// The pair's last row ends with the taller box's bottom corner.
			if !strings.Contains(lines[above], "╰") || !strings.HasSuffix(lines[above], "╯") {
				t.Errorf("line %d above the landed box is not the bottom of a side box: %q", above, lines[above])
			}
		})
	}
}

// TestLandedFrameFitOrder: a short frame gives up the body gaps first, then
// the landed rows one at a time from the bottom, the box's borders with its
// last row, and only then the providers box and the seats box. The needs box
// and the footer stay at every height.
func TestLandedFrameFitOrder(t *testing.T) {
	s, now := withLandings(sidesMainSnap(), landedMainSnap()), wideNow()
	cases := []struct {
		width  int
		golden []string
		whole  int // the height of the whole frame
		gone   int // the tallest height with no landed box
	}{
		{110, landedMainGolden, 40, 31},
		{60, landedNarrowGolden, 48, 40},
	}
	for _, tc := range cases {
		needs := plainBox(needsBox(s, tc.width, now))
		prev := len(tc.golden)
		for height := tc.whole; height >= tc.gone-4; height-- {
			frame := RenderView(s, View{}, tc.width, height, now, false)
			lines := strings.Split(frame, "\n")
			if len(lines) > height {
				t.Errorf("width %d height %d: %d lines", tc.width, height, len(lines))
			}
			for _, row := range needs {
				if !slices.Contains(lines, row) {
					t.Errorf("width %d height %d: the needs box lost a row: %q", tc.width, height, row)
				}
			}
			landed := 0
			if slices.Contains(lines, tc.golden[0]) {
				for _, row := range tc.golden[1 : len(tc.golden)-1] {
					if slices.Contains(lines, row) {
						landed++
					}
				}
			}
			hasProviders := strings.Contains(frame, "╭─ providers")
			if landed > prev {
				t.Errorf("width %d height %d: %d landed rows, more than the %d one row taller", tc.width, height, landed, prev)
			}
			prev = landed
			if height == tc.whole && landed != len(tc.golden)-2 {
				t.Errorf("width %d: the whole frame draws %d of %d landed rows", tc.width, landed, len(tc.golden)-2)
			}
			if height == tc.gone && (landed != 0 || !hasProviders) {
				t.Errorf("width %d height %d: %d landed rows and providers %v, want none and the providers box",
					tc.width, height, landed, hasProviders)
			}
			if !hasProviders && landed != 0 {
				t.Errorf("width %d height %d: the providers box went before the landed rows", tc.width, height)
			}
		}
	}
}

// TestLandedBoxGapWithoutSides: a narrow frame with no seats box and no
// providers box keeps a blank row above the landed box, as above any other
// box.
func TestLandedBoxGapWithoutSides(t *testing.T) {
	s := withLandings(sidesMainSnap(), landedMainSnap())
	s.Team, s.Providers, s.Usage, s.OffHours = nil, nil, nil, nil
	lines := strings.Split(RenderView(s, View{}, 60, 60, wideNow(), false), "\n")
	first := slices.Index(lines, landedNarrowGolden[0])
	if first < 1 {
		t.Fatalf("the frame draws no landed box:\n%s", strings.Join(lines, "\n"))
	}
	if lines[first-1] != "" {
		t.Errorf("line %d above the landed box is not a blank row: %q", first-1, lines[first-1])
	}
}

// TestIdleNarrowHasNoLandedBox: an idle narrow frame that is not quiet keeps
// today's body and draws no landed box; a quiet one draws it
// (TestIdleNarrowFrameMatchesMockup).
func TestIdleNarrowHasNoLandedBox(t *testing.T) {
	s := waitingIdle(withLandings(sidesIdleSnap(), landedMainSnap()))
	if frame := RenderView(s, View{}, 60, 60, providersIdleNow(), false); strings.Contains(frame, "╭─ landed") {
		t.Errorf("the idle narrow frame draws a landed box:\n%s", frame)
	}
}
