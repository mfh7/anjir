package watchdog

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestDecisionLinesStripsEveryMarker checks that a decision line is printed
// without its internal markers: the dialog fingerprint, the dry-run marker and
// the run marker, each alone and all three together.
func TestDecisionLinesStripsEveryMarker(t *testing.T) {
	cases := []struct {
		name string
		line string
		want string
	}{
		{
			name: "fingerprint",
			line: "decide p1: choice: blue by rules [fp:0123456789abcdef]",
			want: "decide p1: choice: blue by rules",
		},
		{
			name: "dry run",
			line: "nudge p1 you went idle [dry-run]",
			want: "nudge p1 you went idle",
		},
		{
			name: "run",
			line: "resume p1 continue [run:7]",
			want: "resume p1 continue",
		},
		{
			name: "all three",
			line: "decide p1: choice: red by kenari (host/m) p=0.9 [fp:0123456789abcdef] [run:7] [dry-run]",
			want: "decide p1: choice: red by kenari (host/m) p=0.9",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			events := []ledger.Event{{Time: "2026-01-01T00:00:00Z", Kind: "watchdog", Line: tc.line}}
			got := DecisionLines(events)
			if len(got) != 1 {
				t.Fatalf("DecisionLines = %v, want one line", got)
			}
			if want := "2026-01-01T00:00:00Z " + tc.want; got[0] != want {
				t.Fatalf("line = %q, want %q", got[0], want)
			}
		})
	}
}

// TestDecisionLinesSelectsDecisions checks which rows are listed: every
// decision prefix and every escalate row, in time order, and nothing else.
func TestDecisionLinesSelectsDecisions(t *testing.T) {
	events := []ledger.Event{
		{Time: "t1", Kind: "watchdog", Line: "decide p1: choice: blue by rules"},
		{Time: "t2", Kind: "watchdog", Line: "answer T-1: rule trust answered question q1"},
		{Time: "t3", Kind: "watchdog", Line: "nudge p1 go on"},
		{Time: "t4", Kind: "watchdog", Line: "resume p1 go on"},
		{Time: "t5", Kind: "watchdog", Line: "relaunch p1 needs the flow"},
		{Time: "t6", Kind: "watchdog", Line: "switch-model p1 needs the flow"},
		{Time: "t7", Kind: "watchdog", Line: "checkpoint p1 no progress"},
		{Time: "t7b", Kind: "watchdog", Line: "manager-nudge m1 what next?"},
		{Time: "t8", Kind: "escalate", Line: "T-1 p1: no output for 20m [run:3]"},
		{Time: "t9", Kind: "watchdog", Line: "gap 5m0s"},
		{Time: "t10", Kind: "watchdog", Line: "nudge-failed p1: no pane"},
		{Time: "t11", Kind: "report", Line: "decide p1: not a watchdog row"},
	}
	got := DecisionLines(events)
	want := []string{
		"t1 decide p1: choice: blue by rules",
		"t2 answer T-1: rule trust answered question q1",
		"t3 nudge p1 go on",
		"t4 resume p1 go on",
		"t5 relaunch p1 needs the flow",
		"t6 switch-model p1 needs the flow",
		"t7 checkpoint p1 no progress",
		"t7b manager-nudge m1 what next?",
		"t8 T-1 p1: no output for 20m",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("DecisionLines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestDecisionLinesEmpty checks that a task without a decision lists nothing.
func TestDecisionLinesEmpty(t *testing.T) {
	if got := DecisionLines(nil); len(got) != 0 {
		t.Fatalf("DecisionLines = %v, want none", got)
	}
}
