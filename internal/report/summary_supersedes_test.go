package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestSummaryShowsSupersedes: the supersedes event prints one line
// "Supersedes: T-n" after the tier reason and before the decision; a task
// without the event prints none.
func TestSummaryShowsSupersedes(t *testing.T) {
	var out bytes.Buffer
	task := ledger.Task{ID: "T-5", Title: "Fix", Tier: "one-shot", Status: "working", Decision: 7}
	events := []ledger.Event{
		{Kind: "tier", Line: "one-shot: default"},
		{Kind: "supersedes", Line: "T-4"},
	}
	if err := Summary(&out, task, nil, events, nil, "", nil); err != nil {
		t.Fatalf("Summary: %v", err)
	}
	want := "Tier reason: one-shot: default\nSupersedes: T-4\nDecision: D-7\n"
	if !strings.Contains(out.String(), want) {
		t.Fatalf("summary:\n%s\nwant it to contain:\n%s", out.String(), want)
	}
	if n := strings.Count(out.String(), "Supersedes:"); n != 1 {
		t.Fatalf("Supersedes lines = %d, want 1", n)
	}

	out.Reset()
	if err := Summary(&out, task, nil, events[:1], nil, "", nil); err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if strings.Contains(out.String(), "Supersedes:") {
		t.Fatalf("summary without the event:\n%s\nwant no Supersedes line", out.String())
	}
}
