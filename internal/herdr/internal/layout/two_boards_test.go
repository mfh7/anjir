package layout

import (
	"slices"
	"testing"
)

// TestPaneTargetsTwoBoards: two floored panes at the top each keep the floor
// while the column has room; a short column lowers both alike so every other
// pane keeps MinOtherRows rows; a column of the two boards only is shared
// equally. Neither board settles under the floor.
func TestPaneTargetsTwoBoards(t *testing.T) {
	for _, tc := range []struct {
		heights []int
		want    []int
		topMin  int
	}{
		{[]int{30, 10, 15, 15}, []int{23, 23, 12, 12}, 23},
		{[]int{20, 10, 10, 10}, []int{20, 20, 5, 5}, 20},
		{[]int{30, 30, 30, 30}, []int{30, 30, 30, 30}, 0},
		{[]int{10, 30}, []int{20, 20}, 0},
	} {
		got, topMin := paneTargets(tc.heights, 23, 2)
		if !slices.Equal(got, tc.want) || topMin != tc.topMin {
			t.Errorf("paneTargets(%v, 23, 2) = %v/%d, want %v/%d", tc.heights, got, topMin, tc.want, tc.topMin)
		}
		if sum(got) != sum(tc.heights) {
			t.Errorf("paneTargets(%v, 23, 2) = %v, does not add up to %d", tc.heights, got, sum(tc.heights))
		}
	}
	// A second board one row under its floor does not settle.
	targets, topMin := paneTargets([]int{23, 22, 15}, 23, 2)
	if heightsSettled([]int{23, 22, 15}, targets, topMin, 2) || !heightsSettled([]int{23, 23, 14}, targets, topMin, 2) {
		t.Errorf("settled wrong around the second board's floor, targets %v/%d", targets, topMin)
	}
}
