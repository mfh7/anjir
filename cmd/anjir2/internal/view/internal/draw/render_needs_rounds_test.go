package draw

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
)

// needsBriefItem is a task that waits for the user in its brief round with the
// given brief-round text.
func needsBriefItem(text string) board.Item {
	return board.Item{
		ID: "T-1", Title: "a stopped task", Status: "stopped",
		Stop:        board.Stop{Why: "brief: blocking: no timeout named", From: "escalate"},
		Stages:      []board.Stage{{Name: "test", State: board.StateFailed}},
		BriefRounds: text,
	}
}

// TestNeedsBriefRounds: the brief row stands right after the why block and
// before the next row at 110 and 50 columns; a long text wraps with every word
// present; an empty text changes no row.
func TestNeedsBriefRounds(t *testing.T) {
	now := wideNow()
	const text = "2 blocked brief rounds on this goal: T-1402, T-1409; the next one needs a yes"

	for _, width := range []int{110, 50} {
		t.Run("width", func(t *testing.T) {
			box := needsBox(needsTaskSnap(needsBriefItem(text)), width, now)
			briefAt := -1
			for i, r := range box {
				if strings.Contains(plainText(r.parts), "  brief ") {
					briefAt = i
					break
				}
			}
			if briefAt < 0 {
				t.Fatalf("box at %d columns has no brief row:\n%s", width, strings.Join(plainBox(box), "\n"))
			}
			// The why block ends right before the brief row; the next row follows
			// the last of the brief's wrapped lines.
			if !strings.Contains(plainText(box[briefAt-1].parts), "  why   ") {
				t.Errorf("row before the brief row at %d is %q, want the why block", width, plainText(box[briefAt-1].parts))
			}
			nextAt := -1
			for i := briefAt + 1; i < len(box); i++ {
				if strings.Contains(plainText(box[i].parts), "  next  ") {
					nextAt = i
					break
				}
			}
			if nextAt < 0 {
				t.Fatalf("box at %d columns has no next row after the brief row:\n%s", width, strings.Join(plainBox(box), "\n"))
			}
			if got := needsBoxText(t, box[briefAt]); !strings.HasPrefix(got, "  brief ") {
				t.Errorf("first brief row at %d = %q, want the brief label", width, got)
			}
			for i := briefAt + 1; i < nextAt; i++ {
				if got := needsBoxText(t, box[i]); !strings.HasPrefix(got, needsGutter) {
					t.Errorf("brief continuation row at %d = %q, want the gutter", width, got)
				}
			}
			// Every row stays inside the box.
			for _, r := range box {
				if got := Cells(plainText(r.parts)); got > width {
					t.Errorf("row %q is %d cells, wider than the box %d", plainText(r.parts), got, width)
				}
			}
		})
	}

	// A long text at 50 columns wraps, and every word of it is there.
	t.Run("long text wraps whole", func(t *testing.T) {
		long := "7 blocked brief rounds on this goal: T-1402, T-1403, T-1404, T-1409, T-1410, +2 more; the next one needs a yes"
		box := needsBox(needsTaskSnap(needsBriefItem(long)), 50, now)
		briefAt := -1
		for i, r := range box {
			if strings.Contains(plainText(r.parts), "  brief ") {
				briefAt = i
				break
			}
		}
		if briefAt < 0 {
			t.Fatalf("no brief row:\n%s", strings.Join(plainBox(box), "\n"))
		}
		var briefLines []string
		for _, r := range box[briefAt:] {
			got := plainText(r.parts)
			if strings.Contains(got, "  next  ") {
				break
			}
			briefLines = append(briefLines, got)
		}
		for _, r := range box {
			if got := plainText(r.parts); Cells(got) > 50 {
				t.Errorf("row %q is %d cells, wider than the box 50", got, Cells(got))
			}
		}
		if len(briefLines) < 2 {
			t.Fatalf("the long text did not wrap:\n%s", strings.Join(briefLines, "\n"))
		}
		joined := strings.Join(briefLines, " ")
		for _, word := range strings.Fields(long) {
			if !strings.Contains(joined, word) {
				t.Errorf("wrapped brief rows lack word %q:\n%s", word, joined)
			}
		}
	})

	// An empty text draws the same rows as a task without the field.
	t.Run("empty text", func(t *testing.T) {
		for _, width := range []int{110, 50} {
			withEmpty := plainBox(needsBox(needsTaskSnap(needsBriefItem("")), width, now))
			without := plainBox(needsBox(needsTaskSnap(board.Item{
				ID: "T-1", Title: "a stopped task", Status: "stopped",
				Stop:   board.Stop{Why: "brief: blocking: no timeout named", From: "escalate"},
				Stages: []board.Stage{{Name: "test", State: board.StateFailed}},
			}), width, now))
			if len(withEmpty) != len(without) {
				t.Fatalf("width %d: empty text has %d rows, want %d", width, len(withEmpty), len(without))
			}
			for i := range withEmpty {
				if withEmpty[i] != without[i] {
					t.Errorf("width %d: row %d = %q, want %q", width, i, withEmpty[i], without[i])
				}
			}
			if strings.Contains(strings.Join(withEmpty, "\n"), "  brief ") {
				t.Errorf("width %d: empty text drew a brief row:\n%s", width, strings.Join(withEmpty, "\n"))
			}
		}
	})
}
