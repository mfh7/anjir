package herdr

import (
	"context"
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
		if got, topMin := paneTargets(tc.heights, 0); !slices.Equal(got, tc.want) || topMin != 0 {
			t.Errorf("paneTargets(%v, 0) = %v/%d, want %v/0", tc.heights, got, topMin, tc.want)
		}
		if got, _ := paneTargets(tc.heights, 0); sum(got) != sum(tc.heights) {
			t.Errorf("paneTargets(%v, 0) = %v, does not add up to %d", tc.heights, got, sum(tc.heights))
		}
	}
}

// TestPaneTargetsFloor: a floor above the equal share goes to the first pane,
// and the other panes share the rest.
func TestPaneTargetsFloor(t *testing.T) {
	got, topMin := paneTargets([]int{5, 20, 20}, 23)
	if want := []int{23, 11, 11}; !slices.Equal(got, want) || topMin != 23 {
		t.Fatalf("paneTargets = %v/%d, want %v/23", got, topMin, want)
	}
}

// TestPaneTargetsFloorBelowShareIsIgnored: a floor the equal share already
// meets changes nothing.
func TestPaneTargetsFloorBelowShareIsIgnored(t *testing.T) {
	got, topMin := paneTargets([]int{10, 40, 40}, 23)
	if want := []int{30, 30, 30}; !slices.Equal(got, want) || topMin != 0 {
		t.Fatalf("paneTargets = %v/%d, want %v/0", got, topMin, want)
	}
}

// TestPaneTargetsFloorCappedByOtherPanes: the floor never takes the last
// minOtherRows rows from another pane.
func TestPaneTargetsFloorCappedByOtherPanes(t *testing.T) {
	got, topMin := paneTargets([]int{5, 15, 10, 10}, 40)
	if want := []int{25, 5, 5, 5}; !slices.Equal(got, want) || topMin != 25 {
		t.Fatalf("paneTargets = %v/%d, want %v/25", got, topMin, want)
	}
	for _, target := range got[1:] {
		if target < minOtherRows {
			t.Fatalf("paneTargets = %v, an other pane falls under %d rows", got, minOtherRows)
		}
	}
}

// TestPaneTargetsOnePane: a column of one pane has nothing to share.
func TestPaneTargetsOnePane(t *testing.T) {
	if got, topMin := paneTargets([]int{40}, 23); !slices.Equal(got, []int{40}) || topMin != 0 {
		t.Fatalf("paneTargets = %v/%d, want the pane's own height and no floor", got, topMin)
	}
}

// TestRebalanceAppliesTopFloor: a board at the top of the column ends at its
// floor and the pane below shares the rest.
func TestRebalanceAppliesTopFloor(t *testing.T) {
	f := simColumn([]int{10, 20})
	c := New(f)
	c.TopPane = "p0"
	c.TopPaneMinRows = 23
	if err := c.Rebalance(context.Background(), "p0"); err != nil {
		t.Fatal(err)
	}
	if got := f.panes[0].height; abs(got-23) > 1 {
		t.Fatalf("top pane height=%d, want its floor of 23", got)
	}
	if got := f.panes[1].height; got < minOtherRows {
		t.Fatalf("other pane height=%d, want at least %d", got, minOtherRows)
	}
	if got := sum(heights(f.panes)); got != 30 {
		t.Fatalf("column rows=%d, want the 30 rows kept", got)
	}
}

// TestRebalanceTopFloorCappedByOtherPanes: the floor is capped so every other
// pane keeps minOtherRows rows.
func TestRebalanceTopFloorCappedByOtherPanes(t *testing.T) {
	f := simColumn([]int{5, 15, 10, 10})
	c := New(f)
	c.TopPane = "p0"
	c.TopPaneMinRows = 23
	if err := c.Rebalance(context.Background(), "p0"); err != nil {
		t.Fatal(err)
	}
	if got := f.panes[0].height; got < minOtherRows {
		t.Fatalf("top pane height=%d, want at least %d", got, minOtherRows)
	}
	for _, p := range f.panes[1:] {
		if p.height < minOtherRows {
			t.Fatalf("heights=%v, want every other pane at least %d rows", heights(f.panes), minOtherRows)
		}
	}
	if got := sum(heights(f.panes)); got != 40 {
		t.Fatalf("column rows=%d, want the 40 rows kept", got)
	}
}

// TestRebalanceTopPaneNotFirstHasNoFloor: the floor applies only when the top
// pane opens the column; a board further down takes the equal share.
func TestRebalanceTopPaneNotFirstHasNoFloor(t *testing.T) {
	f := simColumn([]int{8, 26, 26})
	c := New(f)
	c.TopPane = "p1"
	c.TopPaneMinRows = 23
	if err := c.Rebalance(context.Background(), "p0"); err != nil {
		t.Fatal(err)
	}
	h := heights(f.panes)
	lo, hi := h[0], h[0]
	for _, v := range h {
		lo, hi = min(lo, v), max(hi, v)
	}
	if hi-lo > 1 || abs(h[1]-20) > 1 {
		t.Fatalf("heights=%v, want the equal share of 20 rows", h)
	}
}

// TestRebalanceOnePaneWithFloor: a column of one pane is left alone.
func TestRebalanceOnePaneWithFloor(t *testing.T) {
	f := simColumn([]int{10})
	c := New(f)
	c.TopPane = "p0"
	c.TopPaneMinRows = 23
	if err := c.Rebalance(context.Background(), "p0"); err != nil {
		t.Fatal(err)
	}
	if f.resizeCalls != 0 {
		t.Fatalf("resize calls=%d, want 0", f.resizeCalls)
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
	targets, topMin := paneTargets([]int{22, 19, 19}, 23)
	if topMin != 23 {
		t.Fatalf("topMin = %d, want the 23-row floor", topMin)
	}
	if heightsSettled([]int{22, 19, 19}, targets, topMin) {
		t.Error("a top pane one row under its floor settled")
	}
	if heightsSettled([]int{23, 19, 18}, targets, topMin) != true {
		t.Error("the target heights did not settle")
	}
	targets, topMin = paneTargets([]int{26, 4, 5, 5}, 23)
	if heightsSettled([]int{26, 4, 5, 5}, targets, topMin) {
		t.Error("a pane with four rows settled under the five-row minimum")
	}
	if heightsSettled([]int{24, 6, 5, 5}, targets, topMin) != true {
		t.Error("heights above both minima did not settle")
	}
}

// TestRebalanceLiftsAFlooredTopPane: a column one row short of the floor is
// resized until the top pane keeps it, not left within rounding tolerance.
func TestRebalanceLiftsAFlooredTopPane(t *testing.T) {
	f := simColumn([]int{22, 19, 19})
	c := New(f)
	c.TopPane = "p0"
	c.TopPaneMinRows = 23
	if err := c.Rebalance(context.Background(), "p0"); err != nil {
		t.Fatal(err)
	}
	if got := f.panes[0].height; got < 23 {
		t.Fatalf("top pane height=%d, want its floor of 23", got)
	}
}

// TestRebalanceRestoresTheOtherMinimum: a pane squeezed under five rows is
// resized back, even when every height is within rounding of its target.
func TestRebalanceRestoresTheOtherMinimum(t *testing.T) {
	f := simColumn([]int{26, 4, 5, 5})
	c := New(f)
	c.TopPane = "p0"
	c.TopPaneMinRows = 23
	if err := c.Rebalance(context.Background(), "p0"); err != nil {
		t.Fatal(err)
	}
	for _, p := range f.panes[1:] {
		if p.height < minOtherRows {
			t.Fatalf("heights=%v, want every other pane at least %d rows", heights(f.panes), minOtherRows)
		}
	}
}
