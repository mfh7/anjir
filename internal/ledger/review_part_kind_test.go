package ledger

import "testing"

func TestAddEventAcceptsReviewPartKind(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("review part", "reviewed", "rig/review-part")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.AddEvent(id, "review-part", "A: VERDICT: OK"); err != nil {
		t.Fatalf("AddEvent(review-part): %v", err)
	}
	evs, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	if len(evs) != 1 || evs[0].Kind != "review-part" || evs[0].Line != "A: VERDICT: OK" {
		t.Fatalf("events = %+v, want one review-part event with its line", evs)
	}
	if err := l.AddEvent(id, "review-parts", "x"); err == nil {
		t.Error("AddEvent with an unknown kind: want an error")
	}
}
