package ledger

import "testing"

func TestGateHostKind(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("gate host", "one-shot", "rig/gate")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	const line = "tests ran on a"
	if err := l.AddEvent(id, "gate-host", line); err != nil {
		t.Fatalf("AddEvent(gate-host): %v", err)
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	found := false
	for _, ev := range events {
		if ev.Kind == "gate-host" && ev.Line == line {
			found = true
		}
	}
	if !found {
		t.Fatalf("events = %+v, want the gate-host line %q", events, line)
	}
}
