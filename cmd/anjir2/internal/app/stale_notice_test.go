package app

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// staleTask makes one task in the given status and returns its id.
func staleTask(t *testing.T, l *ledger.Ledger, status string) string {
	t.Helper()
	id, err := l.NewTask("Stale notice fixture", "one-shot", "b")
	if err != nil {
		t.Fatalf("new task: %v", err)
	}
	if err := l.SetStatus(id, status); err != nil {
		t.Fatalf("set status %s: %v", status, err)
	}
	return id
}

// TestStaleStopNotice checks the drop rule of a queued stop notice (D-566): only
// the stop notice of a task that is no longer stopped is stale.
func TestStaleStopNotice(t *testing.T) {
	l := boardTestLedger(t)
	stale := staleStopNotice(l)

	closed := staleTask(t, l, "closed")
	working := staleTask(t, l, "working")
	done := staleTask(t, l, "done")
	stopped := staleTask(t, l, "stopped")

	tests := []struct {
		name string
		text string
		want bool
	}{
		{"closed task", "anjir2: " + closed + " stopped: the test still fails. It needs a decision: anjir2 show " + closed, true},
		{"continued task", "anjir2: " + working + " stopped: idle for 10m. It needs a decision: anjir2 show " + working, true},
		{"done task", "anjir2: " + done + " stopped: the review blocked. It needs a decision: anjir2 show " + done, true},
		{"stopped task", "anjir2: " + stopped + " stopped: the test still fails. It needs a decision: anjir2 show " + stopped, false},
		{"tagged closed task", "[repo-b] anjir2: " + closed + " stopped: the test still fails. It needs a decision: anjir2 show " + closed, true},
		{"tagged stopped task", "[repo-b] anjir2: " + stopped + " stopped: the test still fails. It needs a decision: anjir2 show " + stopped, false},
		{"tagged closed task whose base holds the delimiter", "[repo] suffix] anjir2: " + closed + " stopped: the test still fails. It needs a decision: anjir2 show " + closed, true},
		{"tagged stopped task whose base holds the delimiter", "[repo] suffix] anjir2: " + stopped + " stopped: the test still fails. It needs a decision: anjir2 show " + stopped, false},
		{"outside stop of a closed task", "anjir2: " + closed + " stopped: the pane is gone. Next: anjir2 continue " + closed + " (dry run: continue it)", true},
		{"refused outside stop of a closed task", "anjir2: " + closed + " stopped: the pane is gone. Continue refused: no worktree; close it and relaunch", true},
		{"done notice", "anjir2: " + done + " done (one-shot, 6m19s): Stale notice fixture. Details: anjir2 show " + done, false},
		{"unknown id", "anjir2: T-999 stopped: gone. It needs a decision: anjir2 show T-999", false},
		{"stop notice without an id", "anjir2: stopped: gone", false},
		{"free text", "please look at the failing build", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stale(tt.text); got != tt.want {
				t.Errorf("stale(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}
