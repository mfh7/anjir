package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// narrowFrameLines is the plain lines of one frame of s.
func narrowFrameLines(s board.Snapshot, width, height int, now time.Time) []string {
	return strings.Split(Render(s, width, height, now, false), "\n")
}

// TestNarrowFrameSkeleton: a narrow frame is the two header lines, the narrow
// count strip, the blank line under the strip in the full layout, today's body
// and the narrow footer. Line 0 takes the pane's last cell, like the wide
// header; every other line stays one cell short.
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
			want = append(want, fit(r.parts, LineWidth(w), false))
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
			if n := Cells(line); n > LineWidth(w) {
				t.Errorf("%dx%d: line %d is %d cells, want at most %d: %q", w, h, i+1, n, LineWidth(w), line)
			}
		}
	}
}

// TestNarrowFrameHasNoOldRows: no narrow frame draws the rows the narrow layout
// gave up: the seat strip, the landed line, the ledger line and the watchdog
// line. The last line is the narrow footer, line 0 takes at most the pane's last
// cell and every other line at most LineWidth's, one cell short of the pane.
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
				if n := Cells(line); n > LineWidth(w) {
					t.Errorf("%dx%d: line %d is %d cells, want at most %d: %q", w, h, i+1, n, LineWidth(w), line)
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
