package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

func TestSummaryShowsGateHost(t *testing.T) {
	var out bytes.Buffer
	task := ledger.Task{ID: "T-6", Title: "Gate", Tier: "one-shot", Status: "done"}
	events := []ledger.Event{
		{Kind: "gate-host", Line: "tests ran on a"},
		{Kind: "test", Line: "passed"},
		{Kind: "gate-host", Line: "tests ran on b (a: unreachable)"},
	}
	if err := Summary(&out, task, nil, events, nil, "", nil); err != nil {
		t.Fatalf("Summary: %v", err)
	}
	got := out.String()
	first := "Gate: tests ran on a\n"
	second := "Gate: tests ran on b (a: unreachable)\n"
	i := strings.Index(got, first)
	j := strings.Index(got, second)
	if i < 0 || j < 0 {
		t.Fatalf("summary lacks the gate lines:\n%s", got)
	}
	if i > j {
		t.Fatalf("gate lines out of order:\n%s", got)
	}

	out.Reset()
	if err := Summary(&out, task, nil, events[1:2], nil, "", nil); err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if strings.Contains(out.String(), "Gate: ") {
		t.Fatalf("summary without gate-host events:\n%s\nwant no Gate line", out.String())
	}
}
