package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

func summaryOf(t *testing.T, task ledger.Task) string {
	t.Helper()
	var buf bytes.Buffer
	events := []ledger.Event{{Kind: "tier", Line: "one-shot: clear"}}
	if err := Summary(&buf, task, nil, events, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// TestSummaryDecisionLine: a task with a decision prints "Decision: D-n" right
// after the tier reason; a task without one prints no such line.
func TestSummaryDecisionLine(t *testing.T) {
	task := ledger.Task{ID: "T-1", Title: "x", Tier: "one-shot", Status: "done"}
	if out := summaryOf(t, task); strings.Contains(out, "Decision") {
		t.Errorf("task without a decision printed one:\n%s", out)
	}
	task.Decision = 28
	out := summaryOf(t, task)
	if !strings.Contains(out, "Tier reason: one-shot: clear\nDecision: D-28\nRuns:\n") {
		t.Errorf("Decision line not right after the Tier reason line:\n%s", out)
	}
}
