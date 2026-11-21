package draw

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
)

const waitText = "architect waits for the user (dialog open)"

func waitSnapshot(withTask bool) board.Snapshot {
	needs := board.Group{Name: board.GroupNeeds, Waits: []board.Line{{Kind: "escalate", Text: waitText}}}
	if withTask {
		needs.Items = []board.Item{{ID: "T-4", Title: "fix the login", Tier: "reviewed", Status: "stopped", Created: at(14, 0, 0), Line: board.Line{Kind: "escalate", Text: "needs you"}}}
	}
	return board.Snapshot{
		Repo:   "/r/shop",
		Groups: []board.Group{needs, {Name: board.GroupWorking}, {Name: board.GroupDone}, {Name: board.GroupClosed}},
	}
}

func TestWaitRowOnlyContentOfNeedsYou(t *testing.T) {
	for _, height := range []int{40, 8} {
		got := frameLines(waitSnapshot(false), View{}, height, false)
		text := strings.Join(got, "\n")
		if !strings.Contains(text, "    escalate "+waitText) {
			t.Errorf("height %d: wait row missing:\n%s", height, text)
		}
		if strings.Contains(text, "NEEDS YOU (") {
			t.Errorf("height %d: frame has a group heading:\n%s", height, text)
		}
	}
}

func TestWaitRowAfterTasksInBothViews(t *testing.T) {
	for _, height := range []int{40, 8} {
		text := strings.Join(frameLines(waitSnapshot(true), View{}, height, false), "\n")
		i, j := strings.Index(text, "T-4"), strings.Index(text, waitText)
		if i < 0 || j < i || strings.Contains(text, "NEEDS YOU (") {
			t.Errorf("height %d: wrong frame:\n%s", height, text)
		}
	}
}

func TestNoWaitsNoRow(t *testing.T) {
	s := waitSnapshot(true)
	s.Groups[0].Waits = nil
	text := strings.Join(frameLines(s, View{}, 40, false), "\n")
	if strings.Contains(text, waitText) {
		t.Errorf("frame shows the wait without Waits:\n%s", text)
	}
	s.Groups[0].Items = nil
	if text := strings.Join(frameLines(s, View{}, 40, false), "\n"); strings.Contains(text, "T-4") || strings.Contains(text, "NEEDS YOU") {
		t.Errorf("frame shows a task or a heading with none:\n%s", text)
	}
}

func TestWaitRowIsNotSelectableAndKeptByCompactFit(t *testing.T) {
	if got := selectable(waitSnapshot(false), false, 40); len(got) != 0 {
		t.Errorf("selectable = %v", got)
	}
	// A tight compact frame drops task reason rows first; the wait row stays.
	text := strings.Join(frameLines(waitSnapshot(true), View{}, 6, false), "\n")
	if !strings.Contains(text, waitText) {
		t.Errorf("wait row dropped:\n%s", text)
	}
}
