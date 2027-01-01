package proc

import (
	"testing"
	"time"
)

// TestCreatedAfterSnapshot: created before or at the snapshot stays, after leaves.
func TestCreatedAfterSnapshot(t *testing.T) {
	snapshot := time.Unix(1_700_000_000, 0)
	for _, tc := range []struct {
		created time.Time
		want    bool
	}{{snapshot.Add(-time.Second), false}, {snapshot, false}, {snapshot.Add(time.Second), true}, {time.Time{}, false}} {
		if got := createdAfterSnapshot(tc.created, snapshot); got != tc.want {
			t.Errorf("createdAfterSnapshot(%v) = %v, want %v", tc.created, got, tc.want)
		}
	}
}

// TestCreationTimeZero: FILETIME 0 is unknown: zero time and Elapsed 0.
func TestCreationTimeZero(t *testing.T) {
	if got := creationTime(0); !got.IsZero() {
		t.Errorf("creationTime(0) = %v, want zero", got)
	}
	if got := creationElapsed(time.Time{}, time.Unix(1_700_000_000, 0)); got != 0 {
		t.Errorf("creationElapsed(zero) = %v, want 0", got)
	}
}
