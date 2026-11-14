package ledger

import (
	"path/filepath"
	"testing"
)

// TestRunningRunsOnlyRunning checks that only runs the ledger still records as
// running are returned, and that they come back ordered by run id.
func TestRunningRunsOnlyRunning(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	task, err := l.NewTask("watch", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	first, err := l.StartRun(task, "code-writer", "pi", "m", "p1", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	ended, err := l.StartRun(task, "code-writer", "pi", "m", "p2", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := l.EndRun(ended, "done", "finished"); err != nil {
		t.Fatalf("EndRun: %v", err)
	}
	second, err := l.StartRun(task, "code-reviewer", "pi", "m", "p3", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}

	runs, err := l.RunningRuns()
	if err != nil {
		t.Fatalf("RunningRuns: %v", err)
	}
	if len(runs) != 2 {
		t.Fatalf("runs = %+v, want the two running runs", runs)
	}
	if runs[0].ID != first || runs[1].ID != second {
		t.Fatalf("ids = %d, %d, want %d, %d in id order", runs[0].ID, runs[1].ID, first, second)
	}
	if runs[0].Task != task || runs[0].Pane != "p1" || runs[0].Role != "code-writer" || runs[0].Harness != "pi" {
		t.Fatalf("run = %+v, want the stored fields", runs[0])
	}
	if runs[0].Started.IsZero() {
		t.Fatal("Started is zero")
	}
}

// TestRunningRunsEmpty checks that a ledger with no run returns no run and no
// error.
func TestRunningRunsEmpty(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	runs, err := l.RunningRuns()
	if err != nil || len(runs) != 0 {
		t.Fatalf("RunningRuns = %+v, %v, want none", runs, err)
	}
}

// TestStripMarkers proves the one marker stripper: it removes the watchdog's
// bookkeeping markers and leaves what a person wrote, including other brackets.
func TestStripMarkers(t *testing.T) {
	cases := []struct{ name, line, want string }{
		{"plain", "T-1 w8:p5: no output", "T-1 w8:p5: no output"},
		{"run", "T-1 w8:p5: no output [run:7]", "T-1 w8:p5: no output"},
		{"fingerprint", "decide w8:p5: allow? [fp:00ff12ab]", "decide w8:p5: allow?"},
		{"dry run", "nudge w8:p5: go on [dry-run]", "nudge w8:p5: go on"},
		{"all three", "decide w8:p5: allow? [fp:00ff12ab] [run:7] [dry-run]", "decide w8:p5: allow?"},
		{"marker in the middle", "a [run:2] b", "a b"},
		{"brackets kept", "T-1 w8:p5: see [a] and [tag] [run:1]", "T-1 w8:p5: see [a] and [tag]"},
		{"unterminated kept", "T-1 w8:p5: a [run:1", "T-1 w8:p5: a [run:1"},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := StripMarkers(tc.line); got != tc.want {
				t.Errorf("StripMarkers(%q) = %q, want %q", tc.line, got, tc.want)
			}
		})
	}
}

// TestRunningRunsMalformedStart checks that a run whose started_at does not
// parse as RFC3339Nano is returned with Started set to the zero time, and that
// other runs are still returned in run id order.
func TestRunningRunsMalformedStart(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	task, err := l.NewTask("watch", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	// Create two runs: first will have a malformed start, second will be good.
	badID, err := l.StartRun(task, "code-writer", "pi", "m", "p1", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	goodID, err := l.StartRun(task, "code-reviewer", "pi", "m", "p2", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	// Break the started_at of the first run.
	breakStart(t, l, badID)

	runs, err := l.RunningRuns()
	if err != nil {
		t.Fatalf("RunningRuns: %v; a malformed start must not abort", err)
	}
	if len(runs) != 2 {
		t.Fatalf("runs = %+v, want both running runs", runs)
	}
	// Runs should be in id order.
	if runs[0].ID != badID || runs[1].ID != goodID {
		t.Fatalf("ids = %d, %d, want %d, %d in id order", runs[0].ID, runs[1].ID, badID, goodID)
	}
	// First run should have zero Started time.
	if !runs[0].Started.IsZero() {
		t.Fatalf("first run Started = %v, want zero time", runs[0].Started)
	}
	// Second run should have a valid Started time.
	if runs[1].Started.IsZero() {
		t.Fatal("second run Started is zero, want valid time")
	}
}

// breakStart overwrites a run's started_at with text that is not RFC3339.
func breakStart(t *testing.T, l *Ledger, runID int64) {
	t.Helper()
	// Direct SQL update to corrupt the started_at field.
	_, err := l.db.Exec("UPDATE runs SET started_at = ? WHERE id = ?", "not-rfc3339", runID)
	if err != nil {
		t.Fatalf("update started_at: %v", err)
	}
}
