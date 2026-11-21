package draw

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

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

// rowLine is the plain text of one row.
func rowLine(r row) string {
	parts := make([]string, 0, len(r.parts))
	for _, p := range r.parts {
		parts = append(parts, p.text)
	}
	return strings.Join(parts, "")
}

// finishedText is the plain text of the finished rows of body: the rows that
// start with mark, one per line.
func finishedText(body []row, mark string) string {
	var b strings.Builder
	for _, r := range body {
		if line := rowLine(r); strings.HasPrefix(line, mark+" ") {
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	return b.String()
}

// TestDoneClosedNewestFirst: DONE and CLOSED are drawn newest end time first, a
// tie goes to the higher id, and the "+N more" row of a shortened group comes
// after the rows it keeps.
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

	// A shortened DONE group keeps its newest two rows, then "+1 more".
	body := bodyLines(s, 80, frameNow(), false, "", 40)
	short, cut := shortenFinished(body, s, board.GroupDone)
	if !cut {
		t.Fatal("the three-row DONE group was not shortened")
	}
	want := "✓ T-290  finished task  40m00s  landed\n" +
		"✓ T-291  finished task  40m00s  landed\n" +
		"+1 more\n"
	if got := finishedText(short, "✓") + "+1 more\n"; got != want {
		t.Errorf("shortened DONE group\n got:\n%s\nwant:\n%s", got, want)
	}
	if !strings.Contains(rowText(body), "T-288") {
		t.Error("the unshortened body does not hold T-288")
	}

	// The same rule for CLOSED.
	shortClosed, cut := shortenFinished(body, s, board.GroupClosed)
	if !cut {
		t.Fatal("the three-row CLOSED group was not shortened")
	}
	wantClosed := "- T-102  finished task  40m00s  no longer needed\n" +
		"- T-101  finished task  40m00s  no longer needed\n" +
		"+1 more\n"
	if got := finishedText(shortClosed, "-") + "+1 more\n"; got != wantClosed {
		t.Errorf("shortened CLOSED group\n got:\n%s\nwant:\n%s", got, wantClosed)
	}
}

// TestActivityNewestFirst: the full feed draws its newest entries first, the
// newest directly under the heading, and the compact feed does the same.
func TestActivityNewestFirst(t *testing.T) {
	var entries []board.Entry
	for i := 1; i <= 5; i++ {
		entries = append(entries, board.Entry{
			Time: at(13, 10*i, 0), Task: fmt.Sprintf("T-%d", i), Kind: "test", Line: "go test: running",
		})
	}
	now := frameNow()
	full := activityBlock(entries, 3, now)
	if got := rowLine(full[1]); got != "ACTIVITY" {
		t.Fatalf("second row %q, want the heading", got)
	}
	want := []string{
		"13:50:00 T-5 test go test: running",
		"13:40:00 T-4 test go test: running",
		"13:30:00 T-3 test go test: running",
	}
	var gotFull []string
	for _, r := range full[2:] {
		gotFull = append(gotFull, rowLine(r))
	}
	if !slices.Equal(gotFull, want) {
		t.Errorf("full feed\n got: %v\nwant: %v", gotFull, want)
	}

	var gotCompact []string
	for _, r := range compactActivity(entries, 3, now) {
		gotCompact = append(gotCompact, rowLine(r))
	}
	if !slices.Equal(gotCompact, want) {
		t.Errorf("compact feed\n got: %v\nwant: %v", gotCompact, want)
	}
	if len(compactActivity(entries, 0, now)) != 0 {
		t.Error("a compact feed of no rows has entries")
	}
}

// TestFinishedTasksAreNotSelectable: the DONE and CLOSED rows are drawn newest
// first but they are not task rows of the grid, so the cursor never lands on
// one; a selection that names one marks no row.
func TestFinishedTasksAreNotSelectable(t *testing.T) {
	s := finishedSnapshot()
	room := BodyRoom(s, 40)
	if got := selectable(s, false, room); len(got) != 0 {
		t.Errorf("selectable tasks %v, want none: the board has no open task", got)
	}
	v := View{Selected: "T-290"}.Place(s, 40)
	if v.Selected != "" {
		t.Errorf("selected %q, want no task: a finished row is not selectable", v.Selected)
	}
	if got := RenderView(s, View{Selected: "T-290"}, 80, 40, frameNow(), false); strings.Contains(got, "> ") {
		t.Errorf("a finished row is marked:\n%s", got)
	}
	// The rows themselves stay in end order, newest first.
	body := bodyLines(s, 80, frameNow(), false, "", room)
	if got := finishedText(body, "✓"); !strings.HasPrefix(got, "✓ T-290") || !strings.Contains(got, "✓ T-288") {
		t.Errorf("DONE rows are not newest first:\n%s", got)
	}
	if got := finishedText(body, "-"); !strings.HasPrefix(got, "- T-102") {
		t.Errorf("CLOSED rows are not newest first:\n%s", got)
	}
}
