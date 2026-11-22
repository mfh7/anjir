package board

import (
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestLandedTodayCountsMergesSinceMidnight: only a "landed " merge event at or
// after local midnight of now in now's zone counts; a landing before midnight,
// an apply and a ready merge do not, and neither does a "landed " line of
// another kind.
func TestLandedTodayCountsMergesSinceMidnight(t *testing.T) {
	zone := time.FixedZone("WIB", 7*3600)
	now := time.Date(2026, 11, 22, 10, 0, 0, 0, zone)
	landed := realLine(t, "merge", "landed ")
	applied := realLine(t, "merge", "applied ")
	verified := realLine(t, "merge", "ready: ")
	at := func(day, hour, min int) string {
		return time.Date(2026, 11, day, hour, min, 0, 0, zone).Format(time.RFC3339Nano)
	}
	events := map[string][]ledger.Event{
		"T-1": {{ID: 1, Task: "T-1", Kind: "merge", Time: at(21, 23, 30), Line: landed}},
		"T-2": {{ID: 2, Task: "T-2", Kind: "merge", Time: at(22, 0, 0), Line: landed}},
		"T-3": {{ID: 3, Task: "T-3", Kind: "merge", Time: at(22, 0, 10), Line: landed}},
		"T-4": {{ID: 4, Task: "T-4", Kind: "merge", Time: at(22, 0, 20), Line: applied}},
		"T-5": {{ID: 5, Task: "T-5", Kind: "merge", Time: at(22, 0, 30), Line: verified}},
		"T-6": {{ID: 6, Task: "T-6", Kind: "dispatch", Time: at(22, 1, 0), Line: landed}},
		"T-7": {{ID: 7, Task: "T-7", Kind: "merge", Line: landed}},
	}
	if got := landedToday(events, now); got != 2 {
		t.Errorf("landedToday = %d, want 2", got)
	}
	if snap := buildWith("/r", nil, nil, events, nil, Options{Now: now}); snap.LandedToday != 2 {
		t.Errorf("Snapshot.LandedToday = %d, want 2", snap.LandedToday)
	}
	// Same events, a later day: nothing landed today.
	later := now.Add(24 * time.Hour)
	if got := landedToday(events, later); got != 0 {
		t.Errorf("landedToday a day later = %d, want 0", got)
	}
}
