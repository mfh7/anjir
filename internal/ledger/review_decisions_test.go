package ledger

import (
	"slices"
	"strings"
	"testing"
)

func TestReviewDecisionIDs(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("review decisions", "reviewed", "rig/review-decision")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	line := ReviewDecisionLine([]int64{12, 13}, "architect")
	if line != "D-12,D-13 by architect" {
		t.Fatalf("ReviewDecisionLine = %q, want D-12,D-13 by architect", line)
	}
	if err := l.AddEvent(id, "review-decision", line); err != nil {
		t.Fatalf("AddEvent(review-decision): %v", err)
	}
	evs, err := l.Events(id)
	if err != nil || len(evs) != 1 || evs[0].Kind != "review-decision" || evs[0].Line != line {
		t.Fatalf("events = %+v, %v; want one review-decision event with the line", evs, err)
	}
	if got, err := ReviewDecisionIDs(evs); err != nil || !slices.Equal(got, []int64{12, 13}) {
		t.Fatalf("ReviewDecisionIDs = %v, %v; want [12 13]", got, err)
	}
	events := []Event{
		{Kind: "review-decision", Line: "D-2,D-1 by user"},
		{Kind: "dispatch", Line: "D-9 by user"},
		{Kind: "review-decision", Line: "D-1,D-3 by architect"},
		{Kind: "verdict", Line: "VERDICT: OK"},
	}
	if got, err := ReviewDecisionIDs(events); err != nil || !slices.Equal(got, []int64{2, 1, 3}) {
		t.Fatalf("ReviewDecisionIDs = %v, %v; want [2 1 3]", got, err)
	}
	for _, bad := range []string{"not a decision line", "D-12", "D-0 by user", "D-x by user", "12 by user"} {
		_, err := ReviewDecisionIDs([]Event{{ID: 7, Kind: "review-decision", Line: bad}})
		if err == nil || !strings.Contains(err.Error(), bad) {
			t.Errorf("ReviewDecisionIDs(%q) error = %v, want one quoting the line", bad, err)
		}
	}
}
