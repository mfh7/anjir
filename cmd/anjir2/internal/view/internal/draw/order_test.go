package draw

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/board"
)

// endedItem is a finished task that ran 40 minutes and ended at end.
func endedItem(id string, end time.Time) board.Item {
	return board.Item{
		ID: id, Title: "finished task", Tier: "one-shot", Status: "done",
		Created: end.Add(-40 * time.Minute), Finished: end,
		Line: board.Line{Kind: "merge", Text: "landed on main"},
	}
}

// finishedSnapshot is a board whose DONE group is in id order but not in end
// order, and whose CLOSED group has a tie on the end time. T-290 ended after
// T-288, so id order would stand the older task above.
func finishedSnapshot() board.Snapshot {
	closed := []board.Item{
		endedItem("T-100", at(11, 0, 0)),
		endedItem("T-101", at(11, 30, 0)),
		endedItem("T-102", at(11, 30, 0)),
	}
	for i := range closed {
		closed[i].Status = "closed"
		closed[i].Line = board.Line{Kind: "close", Text: "no longer needed"}
	}
	return board.Snapshot{Repo: "/r/shop", Groups: []board.Group{
		{Name: board.GroupNeeds},
		{Name: board.GroupWorking},
		{Name: board.GroupDone, Items: []board.Item{
			endedItem("T-288", at(13, 0, 0)),
			endedItem("T-290", at(13, 40, 0)),
			endedItem("T-291", at(13, 20, 0)),
		}},
		{Name: board.GroupClosed, Items: closed},
	}}
}

// itemIDs is the ids of items in their order.
func itemIDs(items []board.Item) []string {
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	return ids
}

// lineWithPrefix is the plain text of the row that starts with label.
func lineWithPrefix(frame, label string) string {
	for _, line := range strings.Split(frame, "\n") {
		if strings.HasPrefix(line, label) {
			return line
		}
	}
	return ""
}

// lineText is one line drawn by the frame's own path, cut and styled by fit:
// "" when the line has no row. A wide frame no longer draws the landed line and
// the ledger line, so the tests of those lines build them here.
func lineText(rows []row, width int, color bool) string {
	if len(rows) == 0 {
		return ""
	}
	return fit(rows[0].parts, width, color)
}

// TestDoneClosedNewestFirst: DONE and CLOSED are ordered newest end time first,
// a tie goes to the higher id, and the landed line lists them in that order.
func TestDoneClosedNewestFirst(t *testing.T) {
	s := finishedSnapshot()
	groups := map[string]board.Group{}
	for _, g := range s.Groups {
		groups[g.Name] = g
	}
	if got := itemIDs(displayItems(groups[board.GroupDone])); !slices.Equal(got, []string{"T-290", "T-291", "T-288"}) {
		t.Errorf("DONE order %v, want the task that ended last first: T-290, T-291, T-288", got)
	}
	if got := itemIDs(displayItems(groups[board.GroupClosed])); !slices.Equal(got, []string{"T-102", "T-101", "T-100"}) {
		t.Errorf("CLOSED order %v, want the tie on the higher id: T-102, T-101, T-100", got)
	}
	// Every other group keeps the order of the snapshot.
	needs := board.Group{Name: board.GroupNeeds, Items: []board.Item{
		endedItem("T-1", at(10, 0, 0)), endedItem("T-2", at(12, 0, 0)),
	}}
	if got := itemIDs(displayItems(needs)); !slices.Equal(got, []string{"T-1", "T-2"}) {
		t.Errorf("NEEDS YOU order %v, want the snapshot order T-1, T-2", got)
	}

	// The landed line holds both groups in that order.
	want := "landed  T-290 · T-291 · T-288   closed  T-102 · T-101 · T-100"
	if got := lineText(landedRow(s, LineWidth(100)), LineWidth(100), false); got != want {
		t.Errorf("landed line\n got: %q\nwant: %q", got, want)
	}
}

// TestLandedLineClosedPart: the closed part is there when a closed task is
// among the five newest finished, and absent when five done tasks ended later;
// a board with only a closed task starts the line "closed".
func TestLandedLineClosedPart(t *testing.T) {
	// frameSnapshot's only closed task is among the five newest finished.
	if got := lineText(landedRow(frameSnapshot(), LineWidth(100)), LineWidth(100), false); got != "landed  T-3 · T-2 · T-1   closed  T-5" {
		t.Errorf("frameSnapshot landed line: %q", got)
	}
	// orphanSnapshot has five DONE newer than every CLOSED task.
	if got := lineText(landedRow(orphanSnapshot(), LineWidth(100)), LineWidth(100), false); got != "landed  T-3 · T-13 · T-2 · T-12 · T-1" {
		t.Errorf("orphanSnapshot landed line: %q", got)
	}
	// Only a closed task: the line starts "closed".
	s := board.Snapshot{Repo: "/r/x", Groups: []board.Group{
		{Name: board.GroupClosed, Items: []board.Item{endedItem("T-2", at(13, 0, 0))}},
	}}
	for i := range s.Groups[0].Items {
		s.Groups[0].Items[i].Status = "closed"
	}
	if got := lineText(landedRow(s, LineWidth(100)), LineWidth(100), false); got != "closed  T-2" {
		t.Errorf("closed-only landed line: %q", got)
	}
}

// landedLineRE matches a landed line whose every id is whole: either it starts
// "landed", holds done ids and may hold a closed part, or it starts "closed".
var landedLineRE = regexp.MustCompile(
	`^(landed  T-\d+( · T-\d+)*(   closed  T-\d+( · T-\d+)*)?|closed  T-\d+( · T-\d+)*)$`)

// TestLandedIdsDroppedWhole: at a narrow width the landed ids go whole from the
// end, never cut, and the line is never wider than the frame's lines; from 61
// cells on the line is built by landedRow, since a wide frame draws none.
func TestLandedIdsDroppedWhole(t *testing.T) {
	s := finishedSnapshot()
	for w := 20; w <= 100; w++ {
		var got, frame string
		if w >= wideWidth {
			got = lineText(landedRow(s, LineWidth(w)), LineWidth(w), false)
		} else {
			frame = Render(s, w, 40, frameNow(), false)
			got = lineWithPrefix(frame, "landed")
			if got == "" {
				got = lineWithPrefix(frame, "closed")
			}
		}
		if got == "" {
			t.Fatalf("width %d: no landed line:\n%s", w, frame)
		}
		if n := utf8.RuneCountInString(got); n > w-1 {
			t.Errorf("width %d: landed line is %d runes: %q", w, n, got)
		}
		if !landedLineRE.MatchString(got) {
			t.Errorf("width %d: landed line holds a cut id: %q", w, got)
		}
	}
}

// TestLedgerLineNewestFirst: the ledger line holds the newest entries first,
// each as "<HH:MM> <task> <kind>", whole entries as many as fit. A wide frame
// draws no ledger line, so the 100 and 80-cell lines are built by ledgerRow and
// the 60-cell one comes from the narrow frame.
func TestLedgerLineNewestFirst(t *testing.T) {
	s := frameSnapshot()
	for _, tc := range []struct {
		width int
		want  string
	}{
		{100, "ledger  14:04 T-7 dispatch · 14:04 T-6 test · 14:04 T-6 dispatch · 14:03 T-4 escalate"},
		{80, "ledger  14:04 T-7 dispatch · 14:04 T-6 test · 14:04 T-6 dispatch"},
		{60, "ledger  14:04 T-7 dispatch · 14:04 T-6 test"},
	} {
		var got string
		if tc.width >= wideWidth {
			got = lineText(ledgerRow(s, LineWidth(tc.width), frameNow()), LineWidth(tc.width), false)
		} else {
			got = lineWithPrefix(Render(s, tc.width, 40, frameNow(), false), "ledger")
		}
		if got != tc.want {
			t.Errorf("width %d:\n got %q\nwant %q", tc.width, got, tc.want)
		}
	}
}

// TestLedgerLineKindColors: an entry's kind carries the color kindSGR gives it.
func TestLedgerLineKindColors(t *testing.T) {
	s := board.Snapshot{Repo: "/r/x", Activity: []board.Entry{
		{Time: at(13, 10, 0), Task: "T-1", Kind: "escalate", Line: "x"},
	}}
	line := lineText(ledgerRow(s, LineWidth(100), frameNow()), LineWidth(100), true)
	want := dim + "13:10" + reset + bold + " T-1" + reset + kindSGR["escalate"] + " escalate" + reset
	if !strings.Contains(line, want) {
		t.Errorf("colored entry missing:\n%q", line)
	}
}

// TestLedgerLineEmpty: no entries shows "ledger  no events yet", with the text
// dim.
func TestLedgerLineEmpty(t *testing.T) {
	s := board.Snapshot{Repo: "/r/x"}
	line := lineText(ledgerRow(s, LineWidth(100), frameNow()), LineWidth(100), true)
	if !strings.Contains(line, dim+"  no events yet"+reset) {
		t.Errorf("no-events text not dim:\n%q", line)
	}
	if plain := lineText(ledgerRow(s, LineWidth(100), frameNow()), LineWidth(100), false); !strings.Contains(plain, "ledger  no events yet") {
		t.Errorf("plain ledger line lacks the no-events text: %q", plain)
	}
}

// TestFinishedTasksAreNotSelectable: the ids of the landed line have no grid or
// by-name row, so the cursor never lands on one; a selection that names one
// marks no row. The landed line is read from the narrow frame, the only one that
// draws it.
func TestFinishedTasksAreNotSelectable(t *testing.T) {
	s := finishedSnapshot()
	room := BodyRoom(s, 60, 40)
	if got := selectable(s, false, room); len(got) != 0 {
		t.Errorf("selectable tasks %v, want none: the board has no open task", got)
	}
	v := View{Selected: "T-290"}.Place(s, 60, 40)
	if v.Selected != "" {
		t.Errorf("selected %q, want no task: a landed id is not selectable", v.Selected)
	}
	if got := RenderView(s, View{Selected: "T-290"}, 80, 40, frameNow(), false); strings.Contains(got, "> ") {
		t.Errorf("a landed id is marked:\n%s", got)
	}
	// The landed line itself is unchanged by the selection.
	if got := lineWithPrefix(RenderView(s, View{Selected: "T-290"}, 60, 40, frameNow(), false), "landed"); got != "landed  T-290 · T-291 · T-288   closed  T-102 · T-101" {
		t.Errorf("landed line changed: %q", got)
	}
}
