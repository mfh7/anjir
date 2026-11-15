package flow

import (
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestResumeSkipsEndedHandRun: an ended hand run is not a flow stage, so the
// writer run still decides the resume.
func TestResumeSkipsEndedHandRun(t *testing.T) {
	in := PlanInput{
		Task:         ledger.Task{ID: "T-9", Status: "working"},
		ClientPID:    4242,
		ClientAlive:  func(int) bool { return false },
		WriterSeat:   "code-writer",
		ReviewerSeat: "code-reviewer",
		Worktree:     "/tmp/wt",
		PaneState: func(string) (PaneStatus, error) {
			return PaneStatus{Exists: true, HasAgent: true}, nil
		},
		Reports: func(string, string, time.Time) bool { return false },
		Runs: []ledger.Run{
			{ID: 1, Task: "T-9", Role: "code-reviewer", Origin: ledger.OriginHand, Status: "done", Pane: "hand-pane"},
			{ID: 2, Task: "T-9", Role: "code-writer", Origin: ledger.OriginFlow, Status: "running", Pane: "writer-pane", StartedAt: "2026-01-01T00:00:00Z"},
		},
	}
	plan := PlanResume(in)
	if plan.Stage != StageWriter || plan.Pane != "writer-pane" || plan.RunID != 2 {
		t.Fatalf("plan = %+v, want the writer run", plan)
	}
}

// TestContinueRefusesRunningHandRun: a running hand run blocks a continue,
// whatever its origin, before any stage is planned.
func TestContinueRefusesRunningHandRun(t *testing.T) {
	plan := PlanContinue(ContinueInput{
		Task:           ledger.Task{ID: "T-9", Status: "stopped"},
		Request:        Request{Tier: TierOneShot},
		HasRequest:     true,
		Worktree:       "/tmp/wt",
		WorktreeExists: true,
		WorktreeClean:  true,
		Runs: []ledger.Run{
			{ID: 3, Task: "T-9", Role: "code-reviewer", Origin: ledger.OriginHand, Status: "running"},
		},
		Events: []ledger.Event{{Kind: "cause", Line: causeOutside}},
	})
	if plan.Next != "" || !strings.Contains(plan.Reason, "still running") {
		t.Fatalf("plan = %+v, want a running-run refusal", plan)
	}
}
