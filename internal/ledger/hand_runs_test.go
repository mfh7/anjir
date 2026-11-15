package ledger

import (
	"path/filepath"
	"strings"
	"testing"
)

// handRunLedger returns an open ledger with one task in the given status.
func handRunLedger(t *testing.T, status string) (*Ledger, string) {
	t.Helper()
	l, err := Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	id, err := l.NewTask("a task", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if status != "open" {
		if err := l.SetStatus(id, status); err != nil {
			t.Fatalf("SetStatus: %v", err)
		}
	}
	return l, id
}

// TestHandRunStartsAndEnds: StartHandRun records origin hand, refuses while any
// run is running, and EndHandRuns ends the hand runs and returns their panes.
func TestHandRunStartsAndEnds(t *testing.T) {
	l, id := handRunLedger(t, "stopped")

	first, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "pane-a", "")
	if err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	if _, err := l.StartHandRun(id, "doc-reviewer", "pi", "m1", "pane-b", ""); err == nil || !strings.Contains(err.Error(), "is still running") {
		t.Fatalf("second StartHandRun error = %v, want still running", err)
	}

	panes, err := l.EndHandRuns(id, "", "done")
	if err != nil {
		t.Fatalf("EndHandRuns: %v", err)
	}
	if len(panes) != 1 || panes[0] != "pane-a" {
		t.Fatalf("panes = %v, want pane-a", panes)
	}
	runs, err := l.Runs(id)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %v, %v", runs, err)
	}
	if runs[0].ID != first || runs[0].Status != "done" || runs[0].Origin != OriginHand || !runs[0].EndedAt.Valid {
		t.Fatalf("run = %+v, want the first hand run ended done", runs[0])
	}

	second, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "pane-c", "")
	if err != nil {
		t.Fatalf("StartHandRun after end: %v", err)
	}
	panes, err = l.EndHandRuns(id, "code-reviewer", "closed")
	if err != nil || len(panes) != 1 || panes[0] != "pane-c" {
		t.Fatalf("EndHandRuns by role = %v, %v; want pane-c", panes, err)
	}
	runs, _ = l.Runs(id)
	if runs[1].ID != second || runs[1].Status != "closed" {
		t.Fatalf("second run = %+v, want ended closed", runs[1])
	}

	if _, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "p", ""); err != nil {
		t.Fatalf("third StartHandRun: %v", err)
	}
	if _, err := l.EndHandRuns(id, "doc-reviewer", "closed"); err != nil {
		t.Fatalf("EndHandRuns of another role: %v", err)
	}
	runs, _ = l.Runs(id)
	if runs[2].Status != "running" {
		t.Fatalf("third run status = %q, want still running for another role", runs[2].Status)
	}
}

// TestHandRunRefusesAnOpenTask: a seat opened by hand needs a stopped or done
// task, and a refusal writes no run.
func TestHandRunRefusesAnOpenTask(t *testing.T) {
	l, id := handRunLedger(t, "open")
	if _, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "pane", ""); err == nil || !strings.Contains(err.Error(), "stopped or done") {
		t.Fatalf("StartHandRun on an open task error = %v, want a status refusal", err)
	}
	runs, err := l.Runs(id)
	if err != nil || len(runs) != 0 {
		t.Fatalf("runs = %v, %v; want none", runs, err)
	}
}
