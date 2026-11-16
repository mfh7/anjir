package loop

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestLedgerEventsManagerEventsSinceFilters tests that the ledgerEvents adapter
// correctly filters manager nudge events by the since parameter. It opens a
// real temp ledger, records two manager nudge rows, and checks that ManagerEventsSince
// returns the correct events based on the time filter.
func TestLedgerEventsManagerEventsSinceFilters(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()

	// Record two manager nudge rows through AddEvent with an empty task,
	// like the neighboring tests in watch_exec_ledger_test.go do.
	// The line text is watchdog.EventManagerNudge + " w8:p1 what next?"
	line := watchdog.EventManagerNudge + " w8:p1 what next?"
	if err := l.AddEvent("", "watchdog", line); err != nil {
		t.Fatalf("AddEvent 1: %v", err)
	}
	// Small delay to ensure different timestamps
	time.Sleep(10 * time.Millisecond)
	if err := l.AddEvent("", "watchdog", line); err != nil {
		t.Fatalf("AddEvent 2: %v", err)
	}

	now := time.Now()
	le := ledgerEvents{l: l}

	// Case 1: ManagerEventsSince(time.Time{}) should return both rows
	lines, err := le.ManagerEventsSince(time.Time{})
	if err != nil {
		t.Fatalf("ManagerEventsSince(zero): %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("ManagerEventsSince(zero) = %d rows, want 2", len(lines))
	}
	for i, line := range lines {
		if !strings.HasPrefix(line, watchdog.EventManagerNudge) {
			t.Fatalf("row %d: line = %q, want prefix %q", i, line, watchdog.EventManagerNudge)
		}
	}

	// Case 2: ManagerEventsSince(now - 1 hour) should return both rows
	// (both events were written just now, within the last hour)
	past := now.Add(-1 * time.Hour)
	lines, err = le.ManagerEventsSince(past)
	if err != nil {
		t.Fatalf("ManagerEventsSince(now - 1h): %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("ManagerEventsSince(now - 1h) = %d rows, want 2", len(lines))
	}

	// Case 3: ManagerEventsSince(now + 1 hour) should return NO row
	// (this is the case that fails if the adapter ignores `since`)
	future := now.Add(1 * time.Hour)
	lines, err = le.ManagerEventsSince(future)
	if err != nil {
		t.Fatalf("ManagerEventsSince(now + 1h): %v", err)
	}
	if len(lines) != 0 {
		t.Fatalf("ManagerEventsSince(now + 1h) = %d rows, want 0", len(lines))
	}

	// Case 4: A row of another kind is never returned
	if err := l.AddEvent("", "tier", line); err != nil {
		t.Fatalf("AddEvent other kind: %v", err)
	}
	lines, err = le.ManagerEventsSince(time.Time{})
	if err != nil {
		t.Fatalf("ManagerEventsSince after other kind: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("ManagerEventsSince after other kind = %d rows, want 2 (the other kind excluded)", len(lines))
	}

	// Case 5: A row with a different line prefix is never returned
	wrongLine := "wrong prefix w8:p1 test"
	if err := l.AddEvent("", "watchdog", wrongLine); err != nil {
		t.Fatalf("AddEvent wrong prefix: %v", err)
	}
	lines, err = le.ManagerEventsSince(time.Time{})
	if err != nil {
		t.Fatalf("ManagerEventsSince after wrong prefix: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("ManagerEventsSince after wrong prefix = %d rows, want 2 (wrong prefix excluded)", len(lines))
	}
}
