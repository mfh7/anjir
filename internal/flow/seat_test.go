package flow

import (
	"context"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestWriterSeatIsTheLedgerRole: a run whose request names a writer seat
// records that seat as the role of the writer run, and the pane label names it.
func TestWriterSeatIsTheLedgerRole(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did the thing")
	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Docs", Prompt: "write docs", Harness: "fake", Seat: "doc-writer"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Role != "doc-writer" {
		t.Fatalf("runs = %+v, want one run in the doc-writer role", runs)
	}
}

// TestPlanResumeWriterSeat: a running run in the request's writer seat resumes
// like a writer run, a run in the reviewer seat like a reviewer run; a run in
// another seat is refused.
func TestPlanResumeWriterSeat(t *testing.T) {
	isolateHome(t)
	in := func(role, writerSeat string) PlanInput {
		return PlanInput{
			Task: ledger.Task{ID: "T-1", Status: "working"}, Runs: []ledger.Run{planRun(7, role, "p1", "running")},
			ClientPID: 100, ClientAlive: func(int) bool { return false }, WriterSeat: writerSeat, ReviewerSeat: seatReviewer,
			PaneState: func(string) (PaneStatus, error) { return PaneStatus{Exists: true, HasAgent: true}, nil },
			Reports:   func(string, string, time.Time) bool { return false },
		}
	}
	if got := PlanResume(in("doc-writer", "doc-writer")); got.Stage != StageWriter {
		t.Errorf("doc-writer run, doc-writer request: %+v, want the writer stage", got)
	}
	if got := PlanResume(in("doc-writer", "")); got.Stage != StageNone {
		t.Errorf("doc-writer run, request without a seat: %+v, want a refusal", got)
	}
	if got := PlanResume(in("code-writer", "doc-writer")); got.Stage != StageNone {
		t.Errorf("code-writer run, doc-writer request: %+v, want a refusal", got)
	}
	if got := PlanResume(in("code-reviewer", "doc-writer")); got.Stage != StageReviewer {
		t.Errorf("reviewer-seat run: %+v, want the reviewer stage", got)
	}
}

// isolateHome points HOME and CLAUDE_CONFIG_DIR at temp directories.
func isolateHome(t *testing.T) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}
