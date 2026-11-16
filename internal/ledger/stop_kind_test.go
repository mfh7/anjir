package ledger

import "testing"

func TestAddEventAcceptsStop(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("stop", "one-shot", "rig/stop")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.AddEvent(id, "stop", "stop: SIGTERM to client pid 1234: user asked"); err != nil {
		t.Fatalf("AddEvent(stop): %v", err)
	}
}
