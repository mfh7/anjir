package draw

import (
	"slices"
	"testing"
)

// TestUnmeasuredSeatRows: an unmeasured seat gets one heads-up row with the
// model ((none) for an empty one, as the refresher stores it) and the fix, in
// the words of anjir2 status, and its seats box row ends with a short mark in
// both forms; a board with no unmeasured seat draws no row.
func TestUnmeasuredSeatRows(t *testing.T) {
	if box := headsUpBox(seatsIdleSnap(), 110); box != nil {
		t.Fatalf("idle board draws a heads-up box: %v", plainBox(box))
	}
	s := seatsIdleSnap()
	s.Team[0].Unmeasured = "glm-5-3-flash"
	s.Team[1].Unmeasured = "(none)"
	want := []string{
		"◎ manager  refresh: unmeasured (model glm-5-3-flash: window unknown; anjir2 set refresh.manager.window <tokens>)",
		"◎ architect  refresh: unmeasured (model (none): window unknown; anjir2 set refresh.architect.window <tokens>)",
	}
	if got := headsUpRowsText(t, s, 130); !slices.Equal(got, want) {
		t.Errorf("heads-up rows = %q, want %q", got, want)
	}
	for _, wide := range []bool{true, false} {
		if got := plainText(seatsStateParts(s, s.Team[0], wide)); got != "working refresh: unmeasured" {
			t.Errorf("wide=%v manager state = %q", wide, got)
		}
		if got := plainText(seatsStateParts(s, s.Team[1], wide)); got != "idle refresh: unmeasured" {
			t.Errorf("wide=%v architect state = %q", wide, got)
		}
	}
}
