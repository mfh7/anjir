package ledger

import "testing"

func TestAddEventAcceptsRoute(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("route", "one-shot", "rig/route")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.AddEvent(id, "route", "D-7: continue after T-9"); err != nil {
		t.Fatalf("AddEvent(route): %v", err)
	}
	if err := l.AddEvent(id, "routed", "x"); err == nil {
		t.Fatal("AddEvent(routed) = nil, want the invalid kind error")
	}
}
