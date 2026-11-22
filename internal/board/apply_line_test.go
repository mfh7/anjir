package board

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestItemApplyLine: Item.Apply holds the text of the task's newest
// "apply: onto " line, and stays empty when the ledger has none.
func TestItemApplyLine(t *testing.T) {
	real := realLine(t, "dispatch", "apply: onto ")
	first := "apply: onto main at 1b55754"
	second := "apply: onto main at 9075d2b"

	tests := []struct {
		name   string
		events []ledger.Event
		want   string
	}{
		{name: "no events", events: nil, want: ""},
		{
			name:   "the fixture line",
			events: []ledger.Event{{Kind: "dispatch", Line: real}},
			want:   real,
		},
		{
			name: "newest of two",
			events: []ledger.Event{
				{Kind: "dispatch", Line: first},
				{Kind: "merge", Line: "tests passed on the merge"},
				{Kind: "ready", Line: "ready: verified b93adaf, waits for a clean checkout"},
				{Kind: "dispatch", Line: second},
			},
			want: second,
		},
		{
			name: "the writing line does not count",
			events: []ledger.Event{
				{Kind: "dispatch", Line: "apply: writing onto main at 9075d2b"},
			},
			want: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := applyLine(tc.events); got != tc.want {
				t.Errorf("applyLine = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestItemApplyLineOnAStoppedTask: item keeps the apply line after the apply
// refused and the task stopped, as T-565's land row reads it.
func TestItemApplyLineOnAStoppedTask(t *testing.T) {
	apply := "apply: onto main at 9075d2b"
	events := []ledger.Event{
		{Kind: "dispatch", Line: apply},
		{Kind: "cause", Line: "outside"},
		{Kind: "stopped", Line: "apply refused: git apply found conflicts in internal/flow/continue.go; nothing was written"},
	}
	it := item(ledger.Task{ID: "T-565", Title: "apply crash", Tier: "one-shot", Status: "stopped"}, nil, events)
	if it.Apply != apply {
		t.Errorf("Apply = %q, want %q", it.Apply, apply)
	}
	if it.Line.Kind != "stopped" {
		t.Errorf("Line.Kind = %q, want %q", it.Line.Kind, "stopped")
	}
}

// TestItemApplyLineNone: a task whose ledger has no apply line leaves the
// field empty, as every unlanded task of the board does.
func TestItemApplyLineNone(t *testing.T) {
	events := []ledger.Event{{Kind: "dispatch", Line: "write: DEGEN1b2"}}
	it := item(ledger.Task{ID: "T-570", Title: "odd run-pane action", Tier: "one-shot", Status: "working"}, nil, events)
	if it.Apply != "" {
		t.Errorf("Apply = %q, want empty", it.Apply)
	}
}
