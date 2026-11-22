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
// landed line, and the grid keeps its three selectable rows. No frame draws the
// landed line, so it is read from landedRow.
func TestLandedLeavesFlowLastOut(t *testing.T) {
	s := doneGroupSnapshot(6)
	items := s.Groups[2].Items
	s.FlowLast = []board.Item{items[5], items[4], items[3]} // T-6, T-5, T-4
	if got, want := lineText(landedRow(s, LineWidth(60)), LineWidth(60), false), "landed  T-3 · T-2 · T-1"; got != want {
		t.Errorf("landed line %q, want the three ids off the idle grid %q", got, want)
	}
	if got := lineWithPrefix(Render(s, 60, 40, frameNow(), false), "landed"); got != "" {
		t.Errorf("the narrow frame draws a landed line: %q", got)
	}
	if want := []string{"T-6", "T-5", "T-4"}; !slices.Equal(selectable(s, false, BodyRoom(s, 60, 17)), want) {
		t.Errorf("selectable %v, want the idle grid's tasks %v", selectable(s, false, BodyRoom(s, 60, 17)), want)
	}
	if got := selectable(s, false, BodyRoom(s, 60, 17)); len(got) != 3 {
		t.Errorf("selectable %v, want three idle-grid tasks", got)
	}
}

// TestBodyRoom: BodyRoom is the frame less its footer, its head rows, the count
// strip and, in the full layout, the blank line under the strip; never below 0.
// The rule is the same at every width: a narrow frame's room does not depend on
// the team, the landed tasks or the watchdog line.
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
	empty := fix
	empty.Empty = true
	for _, tc := range []struct {
		name          string
		s             board.Snapshot
		width, height int
		want          int
	}{
		// Full height 40: the footer 1, the two header lines 2, the count strip
		// 1 and the blank line under it 1.
		{"narrow full", fix, 60, 40, 40 - 1 - 2 - 1 - 1},
		{"narrow full without a team", noTeam, 60, 40, 40 - 1 - 2 - 1 - 1},
		{"narrow full without finished tasks", noDone, 60, 40, 40 - 1 - 2 - 1 - 1},
		{"narrow full without the watchdog line", noWatchdog, 60, 40, 40 - 1 - 2 - 1 - 1},
		// Full height 40 at 100 columns: the footer 1, the head 1, the strip 1
		// and the blank line under it 1.
		{"wide full", fix, 100, 40, 40 - 1 - 1 - 1 - 1},
		{"wide full without a team", noTeam, 100, 40, 40 - 1 - 1 - 1 - 1},
		{"wide full without finished tasks", noDone, 100, 40, 40 - 1 - 1 - 1 - 1},
		{"wide full without the watchdog line", noWatchdog, 100, 40, 40 - 1 - 1 - 1 - 1},
		// Compact height 14: no blank line under the strip.
		{"narrow compact", fix, 60, 14, 14 - 1 - 2 - 1},
		{"wide compact", fix, 100, 14, 14 - 1 - 1 - 1},
		// A read error and the empty-board message add a head row.
		{"narrow with an error", errFix, 60, 40, 40 - 1 - 3 - 1 - 1},
		{"wide with an error", errFix, 100, 40, 40 - 1 - 2 - 1 - 1},
		{"narrow empty", empty, 60, 14, 14 - 1 - 3 - 1},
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

// TestLedgerLineAtEveryFullHeight: no frame at 40, 60, 80 or 100 columns and
// any height from 1 to 40 draws the ledger line, and the narrow frames end with
// the narrow footer; the ledger text itself stays pinned by
// TestLedgerLineNewestFirst.
func TestLedgerLineAtEveryFullHeight(t *testing.T) {
	s := frameSnapshot()
	for _, width := range []int{40, 60, 80, 100} {
		for h := 1; h <= 40; h++ {
			lines := strings.Split(Render(s, width, h, frameNow(), false), "\n")
			if i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "ledger") }); i >= 0 {
				t.Errorf("%dx%d: the frame draws the ledger line at %d: %q", width, h, i, lines[i])
			}
			if width >= wideWidth {
				continue
			}
			if last, want := lines[len(lines)-1], plainText(narrowFooterParts(width, h)); last != want {
				t.Errorf("%dx%d: the last line = %q, want the narrow footer %q", width, h, last, want)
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
