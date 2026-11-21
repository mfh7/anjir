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
// landed line, and the grid keeps its three selectable rows.
func TestLandedLeavesFlowLastOut(t *testing.T) {
	s := doneGroupSnapshot(6)
	items := s.Groups[2].Items
	s.FlowLast = []board.Item{items[5], items[4], items[3]} // T-6, T-5, T-4
	frame := Render(s, 80, 40, frameNow(), false)
	if got := lineWithPrefix(frame, "landed"); got != "landed  T-3 · T-2 · T-1" {
		t.Errorf("landed line %q, want the three ids off the idle grid", got)
	}
	if want := []string{"T-6", "T-5", "T-4"}; !slices.Equal(selectable(s, false, BodyRoom(s, 17)), want) {
		t.Errorf("selectable %v, want the idle grid's tasks %v", selectable(s, false, BodyRoom(s, 17)), want)
	}
	if got := selectable(s, false, BodyRoom(s, 17)); len(got) != 3 {
		t.Errorf("selectable %v, want three idle-grid tasks", got)
	}
}

// TestBodyRoom: BodyRoom is the frame less its watchdog line, its head rows,
// the strip, the landed line and, in the full layout, the two blanks and the
// ledger line; never below 0.
func TestBodyRoom(t *testing.T) {
	fix := frameSnapshot()
	// Full height 40: watchdog 1, head 1, strip 1, landed 1, blanks and
	// ledger 3.
	if got, want := BodyRoom(fix, 40), 40-1-1-1-1-3; got != want {
		t.Errorf("full: %d, want %d", got, want)
	}
	// Compact height 14: no blanks, no ledger.
	if got, want := BodyRoom(fix, 14), 14-1-1-1-1; got != want {
		t.Errorf("compact: %d, want %d", got, want)
	}
	// No watchdog line: one row more.
	noWD := fix
	noWD.Watchdog = watchdogstate.Watchdog{}
	if got := BodyRoom(noWD, 40); got != BodyRoom(fix, 40)+1 {
		t.Errorf("without the watchdog line: %d, want %d", got, BodyRoom(fix, 40)+1)
	}
	// No team: the strip row goes.
	noTeam := fix
	noTeam.Team = nil
	if got := BodyRoom(noTeam, 40); got != BodyRoom(fix, 40)+1 {
		t.Errorf("without a team: %d, want %d", got, BodyRoom(fix, 40)+1)
	}
	// No finished task: the landed line goes.
	noDone := fix
	noDone.Groups = slices.Clone(fix.Groups)
	noDone.Groups[2].Items, noDone.Groups[3].Items = nil, nil
	if got := BodyRoom(noDone, 40); got != BodyRoom(fix, 40)+1 {
		t.Errorf("without finished tasks: %d, want %d", got, BodyRoom(fix, 40)+1)
	}
	// A read error adds a head row: one row less.
	errFix := fix
	errFix.Err = "database is locked"
	if got := BodyRoom(errFix, 40); got != BodyRoom(fix, 40)-1 {
		t.Errorf("with an error: %d, want %d", got, BodyRoom(fix, 40)-1)
	}
	// A frame shorter than its fixed rows has no body room.
	if got := BodyRoom(fix, 3); got != 0 {
		t.Errorf("height 3: %d, want 0", got)
	}
}

// TestLedgerLineAtEveryFullHeight: at every full height from 17 to 40, at 80
// and 100 columns, the frame draws the ledger line as the line above the
// watchdog line (or as the last line when there is none); no compact frame has
// one.
func TestLedgerLineAtEveryFullHeight(t *testing.T) {
	s := frameSnapshot()
	for _, width := range []int{80, 100} {
		for h := 17; h <= 40; h++ {
			lines := strings.Split(Render(s, width, h, frameNow(), false), "\n")
			idx := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "ledger") })
			if idx < 0 {
				t.Fatalf("%dx%d: no ledger line:\n%s", width, h, strings.Join(lines, "\n"))
			}
			last := len(lines) - 1
			if lines[last] == "watchdog: running (heartbeat 12s ago)" {
				last--
			}
			if idx != last {
				t.Errorf("%dx%d: ledger at %d, last body line at %d:\n%s", width, h, idx, last, strings.Join(lines, "\n"))
			}
		}
	}
	for h := 1; h <= 16; h++ {
		if got := Render(s, 80, h, frameNow(), false); strings.Contains(got, "\nledger") || strings.HasPrefix(got, "ledger") {
			t.Errorf("height %d: compact frame has a ledger line:\n%s", h, got)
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
	ids := selectable(s, false, BodyRoom(s, 23))
	if want := []string{"T-14", "T-15", "T-16", "T-17"}; !slices.Equal(ids, want) {
		t.Fatalf("selectable %v, want the NEEDS YOU tasks %v", ids, want)
	}
	for _, hidden := range []string{"T-1", "T-2", "T-3", "T-5", "T-8", "T-9"} {
		if slices.Contains(ids, hidden) {
			t.Errorf("%s is selectable though it has no row", hidden)
		}
	}
}
