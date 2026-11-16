package view

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
)

// feedLine matches an activity entry: its time of day comes first.
var feedLine = regexp.MustCompile(`^\d\d:\d\d:\d\d `)

// fullBoardSnapshot is a board with five DONE and five CLOSED tasks, four
// NEEDS YOU tasks with a reason line, and ten activity entries. Its body is 21
// rows, so it fits beside the feed at 35 rows, gives up CLOSED at 27 and both
// DONE and CLOSED at 23.
func fullBoardSnapshot() board.Snapshot {
	var needs, done, closed []board.Item
	for i := 4; i <= 7; i++ {
		needs = append(needs, board.Item{
			ID: fmt.Sprintf("T-%d", i), Title: "waiting task", Tier: "one-shot", Status: "stopped",
			Created: at(13, 0, 0), Line: board.Line{Kind: "escalate", Text: "waiting for the user"},
		})
	}
	for i := 1; i <= 5; i++ {
		done = append(done, board.Item{
			ID: fmt.Sprintf("T-%d", i), Title: "done task", Tier: "one-shot", Status: "done",
			Created: at(10, 0, 0), Finished: at(10, i, 0), Line: board.Line{Kind: "merge", Text: "landed on main"},
		})
	}
	for i := 8; i <= 12; i++ {
		closed = append(closed, board.Item{
			ID: fmt.Sprintf("T-%d", i), Title: "closed task", Tier: "one-shot", Status: "closed",
			Created: at(12, 0, 0), Finished: at(12, i, 0), Line: board.Line{Kind: "close", Text: "no longer needed"},
		})
	}
	s := board.Snapshot{Repo: "/r/shop", Groups: []board.Group{
		{Name: board.GroupNeeds, Items: needs},
		{Name: board.GroupWorking},
		{Name: board.GroupDone, Items: done},
		{Name: board.GroupClosed, Items: closed},
	}}
	for i := 1; i <= 10; i++ {
		s.Activity = append(s.Activity, board.Entry{
			Time: at(13, 30+i, 0), Task: "T-9", Kind: "test", Line: "go test: running",
		})
	}
	return s
}

// flatList is longList with no stage rows, so its compact body is one title row
// per task and the rows left for the feed are easy to count.
func flatList(n int) board.Snapshot {
	s := longList(n)
	for i := range s.Groups[0].Items {
		s.Groups[0].Items[i].Stages = nil
	}
	s.Activity = fullBoardSnapshot().Activity
	return s
}

// feedEntries counts the activity entries of a frame: a row that starts with a
// time of day belongs to the feed, with or without the heading above it.
func feedEntries(lines []string) int {
	count := 0
	for _, line := range lines {
		if feedLine.MatchString(line) {
			count++
		}
	}
	return count
}

// TestRenderKeepsActivityRoom: at the board's least height and above, the full
// layout always draws the ACTIVITY heading with at least four entries, and DONE
// and CLOSED are shortened to their newest two rows plus "+3 more" when they do
// not fit beside it. At 23 rows the frame cuts the CLOSED "+3 more" row too.
func TestRenderKeepsActivityRoom(t *testing.T) {
	s := fullBoardSnapshot()
	for _, tc := range []struct {
		height int
		more   int
	}{
		{23, 1},
		{27, 1},
		{35, 0},
	} {
		lines := strings.Split(Render(s, 100, tc.height, frameNow(), false), "\n")
		if len(lines) > tc.height {
			t.Fatalf("height %d: %d lines", tc.height, len(lines))
		}
		if got := feedEntries(lines); got < 4 {
			t.Errorf("height %d: %d activity entries, want at least 4:\n%s", tc.height, got, strings.Join(lines, "\n"))
		}
		if got := strings.Count(strings.Join(lines, "\n"), "+3 more"); got != tc.more {
			t.Errorf("height %d: %d \"+3 more\" rows, want %d:\n%s", tc.height, got, tc.more, strings.Join(lines, "\n"))
		}
	}
}

// TestRenderShortenedFinishedTasksAreNotSelectable: a task behind "+3 more" has
// no row, so the view cannot select it; the newest two of the group stay.
func TestRenderShortenedFinishedTasksAreNotSelectable(t *testing.T) {
	s := fullBoardSnapshot()
	ids := selectable(s, false, bodyRoom(s, 23))
	for _, hidden := range []string{"T-1", "T-2", "T-3", "T-8", "T-9", "T-10"} {
		if slices.Contains(ids, hidden) {
			t.Errorf("%s is selectable behind \"+3 more\"", hidden)
		}
	}
	for _, shown := range []string{"T-4", "T-5", "T-11", "T-12"} {
		if !slices.Contains(ids, shown) {
			t.Errorf("%s is not selectable, want it among the newest two of its group", shown)
		}
	}
}

// TestRenderCompactActivity: the compact layout draws as many of the newest
// activity entries as it has rows left, at most three, and none when the body
// fills the frame.
func TestRenderCompactActivity(t *testing.T) {
	s := board.Snapshot{Repo: "/r/x", Activity: fullBoardSnapshot().Activity}
	lines := strings.Split(Render(s, 80, 16, frameNow(), false), "\n")
	if got := feedEntries(lines); got != maxCompactFeed {
		t.Fatalf("compact frame has %d activity entries, want %d:\n%s", got, maxCompactFeed, strings.Join(lines, "\n"))
	}
	if strings.Contains(strings.Join(lines, "\n"), "ACTIVITY") {
		t.Errorf("compact frame has the ACTIVITY heading:\n%s", strings.Join(lines, "\n"))
	}
	// A body of twelve title rows fills the compact frame; no row is left.
	s = flatList(12)
	if got := feedEntries(strings.Split(Render(s, 80, 14, frameNow(), false), "\n")); got != 0 {
		t.Errorf("compact frame with no row left has %d activity entries, want none", got)
	}
	// One row left is one entry.
	s = flatList(11)
	lines = strings.Split(Render(s, 80, 14, frameNow(), false), "\n")
	if got := feedEntries(lines); got != 1 {
		t.Errorf("compact frame has %d activity entries, want 1:\n%s", got, strings.Join(lines, "\n"))
	}
}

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

// rowIDs lists the task rows of body, in order.
func rowIDs(body []row) []string {
	var ids []string
	for _, r := range body {
		if r.title {
			ids = append(ids, r.id)
		}
	}
	return ids
}

// TestShortenedFinishedKeepsTheNewestByFinishTime: the two rows DONE keeps are
// the tasks that finished last, not the highest ids.
func TestShortenedFinishedKeepsTheNewestByFinishTime(t *testing.T) {
	s := doneGroupSnapshot(5)
	// T-1 and T-2 finished after the others.
	items := s.Groups[2].Items
	items[0].Finished = at(14, 0, 0)
	items[1].Finished = at(13, 0, 0)
	body := bodyLines(s, 80, frameNow(), false, "", 40)
	out, cut := shortenFinished(body, s, board.GroupDone)
	if !cut {
		t.Fatal("the five-row DONE group was not shortened")
	}
	if got := rowIDs(out); !slices.Equal(got, []string{"T-1", "T-2"}) {
		t.Fatalf("kept rows %v, want the last two to finish: T-1 and T-2", got)
	}
	if !strings.Contains(rowText(out), "+3 more") {
		t.Errorf("shortened group has no \"+3 more\":\n%s", rowText(out))
	}
}

// TestShortenedFinishedLeavesFlowRowsAlone: tasks the board shows under FLOW
// (last 3) are not part of the DONE group, so shortening DONE keeps their rows,
// their stage rows and their selection.
func TestShortenedFinishedLeavesFlowRowsAlone(t *testing.T) {
	s := doneGroupSnapshot(6)
	items := s.Groups[2].Items
	s.FlowLast = []board.Item{items[5], items[4], items[3]} // T-6, T-5, T-4
	body := bodyLines(s, 80, frameNow(), false, "", 40)
	out, cut := shortenFinished(body, s, board.GroupDone)
	if !cut {
		t.Fatal("the three-row DONE group was not shortened")
	}
	if got := rowIDs(out); !slices.Equal(got, []string{"T-6", "T-5", "T-4", "T-3", "T-2"}) {
		t.Fatalf("task rows %v, want FLOW's three then DONE's newest two", got)
	}
	if !strings.Contains(rowText(out), "+1 more") {
		t.Errorf("shortened group has no \"+1 more\":\n%s", rowText(out))
	}
	if n := strings.Count(rowText(out), "write ✓"); n != 3 {
		t.Errorf("%d stage rows, want one per FLOW task", n)
	}
	// The frame is short enough that the group is shortened; on a taller one
	// all three non-FLOW tasks have a row.
	ids := selectable(s, false, bodyRoom(s, 17))
	for _, id := range []string{"T-4", "T-5", "T-6", "T-2", "T-3"} {
		if !slices.Contains(ids, id) {
			t.Errorf("%s is not selectable", id)
		}
	}
	if slices.Contains(ids, "T-1") {
		t.Error("T-1 is selectable behind \"+1 more\"")
	}
}

// rowText is the plain text of body's rows, one per line.
func rowText(body []row) string {
	var b strings.Builder
	for _, r := range body {
		var parts []string
		for _, p := range r.parts {
			parts = append(parts, p.text)
		}
		b.WriteString(strings.Join(parts, ""))
		b.WriteString("\n")
	}
	return b.String()
}
