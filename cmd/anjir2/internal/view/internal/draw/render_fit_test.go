package draw

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// doneGroupSnapshot is a board whose DONE group holds n tasks, T-1 to T-n, each
// finished one minute apart. The caller may move the finish times.
func doneGroupSnapshot(n int) board.Snapshot {
	items := make([]board.Item, 0, n)
	for i := 1; i <= n; i++ {
		items = append(items, board.Item{
			ID: fmt.Sprintf("T-%d", i), Title: "done task", Tier: "one-shot", Status: "done",
			Created: at(10, 0, 0), Finished: at(10, i, 0), Stages: stagesOK(),
			Line: board.Line{Kind: "merge", Text: "landed on main"},
		})
	}
	return board.Snapshot{Repo: "/r/shop", Groups: []board.Group{
		{Name: board.GroupNeeds}, {Name: board.GroupWorking},
		{Name: board.GroupDone, Items: items}, {Name: board.GroupClosed},
	}}
}

// TestLandedLeavesFlowLastOut: the ids the idle grid shows are not in the
// landed line, and the grid keeps its three selectable rows. The frame is 60
// wide: a wide frame draws no landed line.
func TestLandedLeavesFlowLastOut(t *testing.T) {
	s := doneGroupSnapshot(6)
	items := s.Groups[2].Items
	s.FlowLast = []board.Item{items[5], items[4], items[3]} // T-6, T-5, T-4
	frame := Render(s, 60, 40, frameNow(), false)
	if got := lineWithPrefix(frame, "landed"); got != "landed  T-3 · T-2 · T-1" {
		t.Errorf("landed line %q, want the three ids off the idle grid", got)
	}
	if want := []string{"T-6", "T-5", "T-4"}; !slices.Equal(selectable(s, false, BodyRoom(s, 60, 17)), want) {
		t.Errorf("selectable %v, want the idle grid's tasks %v", selectable(s, false, BodyRoom(s, 60, 17)), want)
	}
	if got := selectable(s, false, BodyRoom(s, 60, 17)); len(got) != 3 {
		t.Errorf("selectable %v, want three idle-grid tasks", got)
	}
}

// TestBodyRoom: BodyRoom is the frame less its bottom line and its head rows,
// the strip, and the rows only the full layout adds; never below 0. A wide frame
// keeps the footer, the count strip and, in the full layout, the blank line
// under the strip; it has no team strip, no landed line and no ledger line. A
// narrow frame keeps its seat strip only with a team, its landed line when
// something landed, and, in the full layout, the two blanks and the ledger line.
// The bottom line is the footer in a wide frame and the watchdog line in a
// narrow one, so the two counts differ only when there is no watchdog line to
// draw.
func TestBodyRoom(t *testing.T) {
	fix := frameSnapshot()
	noWatchdog := fix
	noWatchdog.Watchdog = watchdogstate.Watchdog{}
	noTeam := fix
	noTeam.Team = nil
	noDone := fix
	noDone.Groups = slices.Clone(fix.Groups)
	noDone.Groups[2].Items, noDone.Groups[3].Items = nil, nil
	errFix := fix
	errFix.Err = "database is locked"
	for _, tc := range []struct {
		name          string
		s             board.Snapshot
		width, height int
		want          int
	}{
		// Full height 40: the bottom line 1, the head 1, the strip 1, the
		// landed line 1, and the two blanks with the ledger line 3.
		{"narrow full", fix, 60, 40, 40 - 1 - 1 - 1 - 1 - 3},
		// Full height 40: the footer 1, the head 1, the count strip 1 and the
		// blank line under it 1.
		{"wide full", fix, 100, 40, 40 - 1 - 1 - 1 - 1},
		// Compact height 14: no blanks, no ledger line.
		{"narrow compact", fix, 60, 14, 14 - 1 - 1 - 1 - 1},
		// Compact height 14: no blank line under the strip.
		{"wide compact", fix, 100, 14, 14 - 1 - 1 - 1},
		// No watchdog line: a narrow frame has no bottom line then, a wide
		// one keeps its footer.
		{"narrow without the watchdog line", noWatchdog, 60, 40, 40 - 0 - 1 - 1 - 1 - 3},
		{"wide without the watchdog line", noWatchdog, 100, 40, 40 - 1 - 1 - 1 - 1},
		// No team: a narrow frame loses its strip row, a wide frame keeps
		// its count strip.
		{"narrow without a team", noTeam, 60, 40, 40 - 1 - 1 - 0 - 1 - 3},
		{"wide without a team", noTeam, 100, 40, 40 - 1 - 1 - 1 - 1},
		// No finished task: a narrow frame loses its landed line, a wide
		// frame has none to lose.
		{"narrow without finished tasks", noDone, 60, 40, 40 - 1 - 1 - 1 - 0 - 3},
		{"wide without finished tasks", noDone, 100, 40, 40 - 1 - 1 - 1 - 1},
		// A read error adds a head row.
		{"narrow with an error", errFix, 60, 40, 40 - 1 - 2 - 1 - 1 - 3},
		{"wide with an error", errFix, 100, 40, 40 - 1 - 2 - 1 - 1},
		// A frame shorter than its fixed rows has no body room.
		{"narrow height 3", fix, 60, 3, 0},
		{"wide height 3", fix, 100, 3, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := BodyRoom(tc.s, tc.width, tc.height); got != tc.want {
				t.Errorf("BodyRoom(%d, %d) = %d, want %d", tc.width, tc.height, got, tc.want)
			}
		})
	}
}

// TestLedgerLineAtEveryFullHeight: at every full height from 17 to 40, at 40
// and 60 columns, the frame draws the ledger line as the line above the watchdog
// line; no compact frame has a ledger line, and no wide frame has one at any
// full height.
func TestLedgerLineAtEveryFullHeight(t *testing.T) {
	s := frameSnapshot()
	for _, width := range []int{40, 60} {
		for h := 17; h <= 40; h++ {
			lines := strings.Split(Render(s, width, h, frameNow(), false), "\n")
			idx := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "ledger") })
			if idx < 0 {
				t.Fatalf("%dx%d: no ledger line:\n%s", width, h, strings.Join(lines, "\n"))
			}
			last := len(lines) - 1
			if lines[last] != s.Watchdog.Line {
				t.Fatalf("%dx%d: the last line is not the watchdog line: %q", width, h, lines[last])
			}
			if idx != last-1 {
				t.Errorf("%dx%d: ledger at %d, the line above the watchdog line at %d:\n%s", width, h, idx, last-1, strings.Join(lines, "\n"))
			}
		}
	}
	for h := 1; h <= 16; h++ {
		if got := Render(s, 80, h, frameNow(), false); strings.Contains(got, "\nledger") || strings.HasPrefix(got, "ledger") {
			t.Errorf("height %d: compact frame has a ledger line:\n%s", h, got)
		}
	}
	for _, width := range []int{80, 100} {
		for h := 17; h <= 40; h++ {
			for _, line := range strings.Split(Render(s, width, h, frameNow(), false), "\n") {
				if strings.HasPrefix(line, "ledger") {
					t.Errorf("%dx%d: a wide frame draws the ledger line: %q", width, h, line)
				}
			}
		}
	}
}

// TestRenderShortenedFinishedTasksAreNotSelectable is kept for its
// selectability assertion: only the tasks with a grid or by-name row are
// selectable; the ids of the landed line never are.
func TestRenderShortenedFinishedTasksAreNotSelectable(t *testing.T) {
	var needs []board.Item
	for i := 14; i <= 17; i++ {
		needs = append(needs, board.Item{
			ID: fmt.Sprintf("T-%d", i), Title: "waiting task", Tier: "one-shot", Status: "stopped",
			Created: at(13, 0, 0), Line: board.Line{Kind: "escalate", Text: "waiting for the user"},
		})
	}
	s := frameSnapshot()
	s.Groups[0].Items = needs
	s.Groups[1].Items = nil
	ids := selectable(s, false, BodyRoom(s, 60, 23))
	if want := []string{"T-14", "T-15", "T-16", "T-17"}; !slices.Equal(ids, want) {
		t.Fatalf("selectable %v, want the NEEDS YOU tasks %v", ids, want)
	}
	for _, hidden := range []string{"T-1", "T-2", "T-3", "T-5", "T-8", "T-9"} {
		if slices.Contains(ids, hidden) {
			t.Errorf("%s is selectable though it has no row", hidden)
		}
	}
}
