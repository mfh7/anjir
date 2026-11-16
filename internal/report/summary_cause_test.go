package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

func TestSummaryShowsCauseAndVerifiedSha(t *testing.T) {
	var stopped bytes.Buffer
	stoppedTask := ledger.Task{ID: "T-1", Title: "Stopped", Tier: "one-shot", Status: "stopped"}
	stoppedEvents := []ledger.Event{{Kind: "cause", Line: "outside"}}
	if err := Summary(&stopped, stoppedTask, nil, stoppedEvents, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stopped.String(), "stop cause: outside") {
		t.Fatalf("summary lacks the stop cause:\n%s", stopped.String())
	}

	var landed bytes.Buffer
	landedTask := ledger.Task{ID: "T-2", Title: "Landed", Tier: "one-shot", Status: "done"}
	landedEvents := []ledger.Event{{Kind: "merge", Line: "landed t/2 into main as abc123; verified def456"}}
	if err := Summary(&landed, landedTask, nil, landedEvents, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	out := landed.String()
	if !strings.Contains(out, "abc123") || !strings.Contains(out, "def456") {
		t.Fatalf("summary lacks both shas:\n%s", out)
	}
}

func TestSummaryStopReason(t *testing.T) {
	var out bytes.Buffer
	task := ledger.Task{ID: "T-1", Title: "Stopped", Tier: "one-shot", Status: "stopped"}
	events := []ledger.Event{
		{Kind: "escalate", Line: "old reason"},
		{Kind: "cause", Line: "outside"},
		{Kind: "escalate", Line: "blocking after the hand writer; worktree kept at /x"},
	}
	if err := Summary(&out, task, nil, events, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	want := "stop cause: outside\nstop reason: blocking after the hand writer; worktree kept at /x\n"
	if !strings.Contains(out.String(), want) {
		t.Fatalf("summary lacks the stop reason after the cause:\n%s", out.String())
	}

	out.Reset()
	if err := Summary(&out, task, nil, nil, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "stop reason") {
		t.Fatalf("summary has a reason without an escalate event:\n%s", out.String())
	}
}
