package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestSummaryMarksAHandRun: a run opened by hand is marked in the run line, so
// the summary says the work came from a seat the user opened.
func TestSummaryMarksAHandRun(t *testing.T) {
	var out bytes.Buffer
	task := ledger.Task{ID: "T-1", Title: "Hand", Tier: "one-shot", Status: "done"}
	runs := []ledger.Run{{
		Role: "code-reviewer", Harness: "pi", Model: "m1", Status: "done",
		StartedAt: "2026-01-01T00:00:00Z", Origin: ledger.OriginHand,
	}}
	if err := Summary(&out, task, runs, nil, nil, "", nil); err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if !strings.Contains(out.String(), "(hand)") {
		t.Fatalf("summary has no (hand) mark:\n%s", out.String())
	}
}
