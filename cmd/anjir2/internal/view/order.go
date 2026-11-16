package view

import (
	"slices"

	"github.com/mfh7/anjir/v2/internal/board"
)

// displayItems is the group's tasks in the order the frame draws them: DONE and
// CLOSED newest first by end time, every other group as the snapshot keeps it.
func displayItems(g board.Group) []board.Item {
	if g.Name != board.GroupDone && g.Name != board.GroupClosed {
		return g.Items
	}
	out := slices.Clone(g.Items)
	slices.SortStableFunc(out, func(a, b board.Item) int {
		if c := finishedEnd(b).Compare(finishedEnd(a)); c != 0 {
			return c
		}
		return board.IDCmp(b.ID, a.ID)
	})
	return out
}
