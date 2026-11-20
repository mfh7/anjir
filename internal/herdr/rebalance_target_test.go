package herdr

import (
	"context"
	"testing"

	"github.com/mfh7/anjir/v2/internal/herdr/internal/layout"
)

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
	if got := f.panes[1].height; got < layout.MinOtherRows {
		t.Fatalf("other pane height=%d, want at least %d", got, layout.MinOtherRows)
	}
	if got := sum(heights(f.panes)); got != 30 {
		t.Fatalf("column rows=%d, want the 30 rows kept", got)
	}
}

// TestRebalanceTopFloorCappedByOtherPanes: the floor is capped so every other
// pane keeps layout.MinOtherRows rows.
func TestRebalanceTopFloorCappedByOtherPanes(t *testing.T) {
	f := simColumn([]int{5, 15, 10, 10})
	c := New(f)
	c.TopPane = "p0"
	c.TopPaneMinRows = 23
	if err := c.Rebalance(context.Background(), "p0"); err != nil {
		t.Fatal(err)
	}
	if got := f.panes[0].height; got < layout.MinOtherRows {
		t.Fatalf("top pane height=%d, want at least %d", got, layout.MinOtherRows)
	}
	for _, p := range f.panes[1:] {
		if p.height < layout.MinOtherRows {
			t.Fatalf("heights=%v, want every other pane at least %d rows", heights(f.panes), layout.MinOtherRows)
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
		if p.height < layout.MinOtherRows {
			t.Fatalf("heights=%v, want every other pane at least %d rows", heights(f.panes), layout.MinOtherRows)
		}
	}
}
