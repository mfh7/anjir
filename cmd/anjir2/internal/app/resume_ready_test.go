package app

import (
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// readyResumeLedger opens a ledger in a temporary directory.
func readyResumeLedger(t *testing.T) *ledger.Ledger {
	t.Helper()
	l, err := ledger.Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// TestFinishedByThisResumeReportsReady pins that a resume that moved a working
// task to ready reports it like a landing, and a resume of an already ready
// task reports nothing.
func TestFinishedByThisResumeReportsReady(t *testing.T) {
	l := readyResumeLedger(t)

	id, err := l.NewTask("Ready resume", "one-shot", "t/ready-resume")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	before, beforeErr := l.Task(id)
	if beforeErr != nil {
		t.Fatal(beforeErr)
	}
	if err := l.SetStatus(id, "ready"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	if !finishedByThisResume(l, id, before, beforeErr) {
		t.Error("working -> ready: finishedByThisResume = false, want true")
	}

	after, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if finishedByThisResume(l, id, after, nil) {
		t.Error("ready -> ready: finishedByThisResume = true, want false")
	}
}
