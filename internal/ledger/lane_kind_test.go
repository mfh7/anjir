package ledger

import "testing"

func TestAddEventAcceptsLaneKind(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("lane", "reviewed", "rig/lane")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.AddEvent(id, "lane", "lane review a/one -> a/two: 512 changed lines over cap 300"); err != nil {
		t.Fatalf("AddEvent(lane): %v", err)
	}
	if err := l.AddEvent(id, "lane-cap", "x"); err == nil {
		t.Error("AddEvent with an unknown kind: want an error")
	}
}
