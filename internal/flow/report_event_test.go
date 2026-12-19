package flow

import (
	"context"
	"strings"
	"testing"
)

// TestWriterReportStoredWhole: a writer report of about 5700 bytes, whose last
// line is OUTCOME, is stored whole as the task's report event, so a reviewer
// that reads the task's events sees the line (GitHub #39).
func TestWriterReportStoredWhole(t *testing.T) {
	var b strings.Builder
	for b.Len() < 5700 {
		b.WriteString("## Section\nran go test ./... and quoted its output: ok  example.com/pkg  0.01s\n")
	}
	b.WriteString("OUTCOME: done")
	rep := b.String()
	e := newEnv(t)
	e.herdr.onRun = e.workerReports(rep)
	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	got := eventLines(t, e.led, id, "report")
	if len(got) != 1 || got[0] != rep {
		n := 0
		if len(got) == 1 {
			n = len([]rune(got[0]))
		}
		t.Fatalf("report events = %d, stored %d runes, want one event of the whole %d-rune report", len(got), n, len([]rune(rep)))
	}
}
