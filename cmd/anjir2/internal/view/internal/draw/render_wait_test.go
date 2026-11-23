package draw

import (
	"slices"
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
	// The stopped T-4's needs-you box draws the first "T-4" now, so the row the
	// wait row follows is the tickets box's top, and the heights are the ones
	// whose room reaches the wait row under the needs box and the cards.
	for _, height := range []int{40, 14} {
		text := strings.Join(frameLines(waitSnapshot(true), View{}, height, false), "\n")
		i, j := strings.Index(text, "╭─ tickets"), strings.Index(text, waitText)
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

// TestWaitRowIsNotSelectableAndKeptByCompactFit: the wait row belongs to no task,
// so nothing selects it and the compact fit never gives it up: it is no detail
// row, so the body keeps it however short the room is. A frame with room for it
// shows it under the card box of the one task.
func TestWaitRowIsNotSelectableAndKeptByCompactFit(t *testing.T) {
	if got := selectable(waitSnapshot(false), false, 40); len(got) != 0 {
		t.Errorf("selectable = %v", got)
	}
	s := waitSnapshot(true)
	var body []string
	for _, r := range bodyLines(s, 80, frameNow(), true, "", BodyRoom(s, 80, 6)) {
		body = append(body, plainText(r.parts))
	}
	if !slices.ContainsFunc(body, func(l string) bool { return strings.Contains(l, waitText) }) {
		t.Errorf("the wait row is not in the body:\n%s", strings.Join(body, "\n"))
	}
	// The needs box of T-4 and the card box take ten body rows, so height 14 is
	// the compact frame whose room reaches the wait row.
	text := strings.Join(frameLines(s, View{}, 14, false), "\n")
	if !strings.Contains(text, waitText) {
		t.Errorf("wait row dropped:\n%s", text)
	}
}
