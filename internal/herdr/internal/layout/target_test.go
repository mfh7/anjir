package layout

import (
	"slices"
	"testing"
)

// TestPaneTargetsEqual: without a floor the targets are an equal share that
// adds up to the column's rows.
func TestPaneTargetsEqual(t *testing.T) {
	for _, tc := range []struct {
		heights []int
		want    []int
	}{
		{[]int{30, 30, 30, 30}, []int{30, 30, 30, 30}},
		{[]int{20, 80}, []int{50, 50}},
		{[]int{10, 20, 30}, []int{20, 20, 20}},
		{[]int{10, 20, 31}, []int{20, 21, 20}},
		{[]int{100}, []int{100}},
	} {
		if got, topMin := paneTargets(tc.heights, 0, 1); !slices.Equal(got, tc.want) || topMin != 0 {
			t.Errorf("paneTargets(%v, 0, 1) = %v/%d, want %v/0", tc.heights, got, topMin, tc.want)
		}
		if got, _ := paneTargets(tc.heights, 0, 1); sum(got) != sum(tc.heights) {
			t.Errorf("paneTargets(%v, 0, 1) = %v, does not add up to %d", tc.heights, got, sum(tc.heights))
		}
	}
}

// TestPaneTargetsFloor: a floor above the equal share goes to the first pane,
// and the other panes share the rest.
func TestPaneTargetsFloor(t *testing.T) {
	got, topMin := paneTargets([]int{5, 20, 20}, 23, 1)
	if want := []int{23, 11, 11}; !slices.Equal(got, want) || topMin != 23 {
		t.Fatalf("paneTargets = %v/%d, want %v/23", got, topMin, want)
	}
}

// TestPaneTargetsFloorBelowShareIsIgnored: a floor the equal share already
// meets changes nothing.
func TestPaneTargetsFloorBelowShareIsIgnored(t *testing.T) {
	got, topMin := paneTargets([]int{10, 40, 40}, 23, 1)
	if want := []int{30, 30, 30}; !slices.Equal(got, want) || topMin != 0 {
		t.Fatalf("paneTargets = %v/%d, want %v/0", got, topMin, want)
	}
}

// TestPaneTargetsFloorCappedByOtherPanes: the floor never takes the last
// MinOtherRows rows from another pane.
func TestPaneTargetsFloorCappedByOtherPanes(t *testing.T) {
	got, topMin := paneTargets([]int{5, 15, 10, 10}, 40, 1)
	if want := []int{25, 5, 5, 5}; !slices.Equal(got, want) || topMin != 25 {
		t.Fatalf("paneTargets = %v/%d, want %v/25", got, topMin, want)
	}
	for _, target := range got[1:] {
		if target < MinOtherRows {
			t.Fatalf("paneTargets = %v, an other pane falls under %d rows", got, MinOtherRows)
		}
	}
}

// TestPaneTargetsOnePane: a column of one pane has nothing to share.
func TestPaneTargetsOnePane(t *testing.T) {
	if got, topMin := paneTargets([]int{40}, 23, 1); !slices.Equal(got, []int{40}) || topMin != 0 {
		t.Fatalf("paneTargets = %v/%d, want the pane's own height and no floor", got, topMin)
	}
}

func sum(v []int) int {
	total := 0
	for _, n := range v {
		total += n
	}
	return total
}

// TestHeightsSettledKeepsHardMinima: a column within rounding of its targets
// does not settle while the floor or the five rows of another pane are
// crossed.
func TestHeightsSettledKeepsHardMinima(t *testing.T) {
	targets, topMin := paneTargets([]int{22, 19, 19}, 23, 1)
	if topMin != 23 {
		t.Fatalf("topMin = %d, want the 23-row floor", topMin)
	}
	if heightsSettled([]int{22, 19, 19}, targets, topMin, 1) {
		t.Error("a top pane one row under its floor settled")
	}
	if heightsSettled([]int{23, 19, 18}, targets, topMin, 1) != true {
		t.Error("the target heights did not settle")
	}
	targets, topMin = paneTargets([]int{26, 4, 5, 5}, 23, 1)
	if heightsSettled([]int{26, 4, 5, 5}, targets, topMin, 1) {
		t.Error("a pane with four rows settled under the five-row minimum")
	}
	if heightsSettled([]int{24, 6, 5, 5}, targets, topMin, 1) != true {
		t.Error("heights above both minima did not settle")
	}
}
