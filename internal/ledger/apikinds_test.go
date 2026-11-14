package ledger

import "testing"

func TestAddEventAcceptsAPIKinds(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("api", "one-shot", "rig/api")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	for _, kind := range []string{"api-block", "api-clear"} {
		if err := l.AddEvent(id, kind, "api error: usage_limit_reached"); err != nil {
			t.Errorf("AddEvent(%s): %v", kind, err)
		}
	}
	if err := l.AddEvent(id, "api-other", "x"); err == nil {
		t.Error("AddEvent with an unknown kind: want an error")
	}
}
