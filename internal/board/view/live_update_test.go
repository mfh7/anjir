package view

import (
	"bytes"
	"errors"
	"testing"
)

// TestLiveTickReturnsErrUpdated: a tick with updated true ends the loop with
// ErrUpdated and draws nothing; a nil updated never ends it.
func TestLiveTickReturnsErrUpdated(t *testing.T) {
	snap := frameSnapshot()
	var out bytes.Buffer
	l := testLoop(&snap, nil, &out)
	l.updated = func() bool { return true }

	out.Reset()
	if err := l.tick(); !errors.Is(err, ErrUpdated) {
		t.Fatalf("tick with updated true: %v, want ErrUpdated", err)
	}
	if out.Len() != 0 {
		t.Errorf("tick with updated true drew %d bytes, want none", out.Len())
	}

	l.updated = nil
	out.Reset()
	if err := l.tick(); err != nil {
		t.Fatalf("tick with nil updated: %v, want nil", err)
	}
	if out.Len() == 0 {
		t.Error("tick with nil updated did not draw")
	}
}
