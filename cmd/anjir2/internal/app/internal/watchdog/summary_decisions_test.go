package watchdog_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
	report "github.com/mfh7/anjir/v2/internal/report"
)

// TestSummaryWatchdogDecisionsBlock checks the "Watchdog decisions:" block: one
// line per decision in time order, in the form "- <time> <line>", and no block
// at all when the task has no decision.
func TestSummaryWatchdogDecisionsBlock(t *testing.T) {
	task := ledger.Task{ID: "T-1", Title: "Decided", Tier: "one-shot", Status: "done"}
	cases := []struct {
		name      string
		decisions []string
		want      string
	}{
		{
			name: "no decision has no block",
			want: "Task: T-1 — Decided\nTier: one-shot\nStatus: done\nRuns:\nDiffstat:\n",
		},
		{
			name: "rules decide, model with p=empty, typed probability, dry run and escalate",
			decisions: []string{
				"2026-01-01T00:00:01Z decide p1: folder-trust: yes by rules",
				"2026-01-01T00:00:02Z decide p1: choice: blue by kenari (host/qwen3:free) p=empty",
				"2026-01-01T00:00:03Z decide p1: choice: red by kenari (host/qwen3:free) p=0.91",
				"2026-01-01T00:00:04Z nudge p1 you went idle without filing a report",
				"2026-01-01T00:00:05Z T-1 p1: no output for 20m",
			},
			want: "Task: T-1 — Decided\nTier: one-shot\nStatus: done\nRuns:\n" +
				"Watchdog decisions:\n" +
				"- 2026-01-01T00:00:01Z decide p1: folder-trust: yes by rules\n" +
				"- 2026-01-01T00:00:02Z decide p1: choice: blue by kenari (host/qwen3:free) p=empty\n" +
				"- 2026-01-01T00:00:03Z decide p1: choice: red by kenari (host/qwen3:free) p=0.91\n" +
				"- 2026-01-01T00:00:04Z nudge p1 you went idle without filing a report\n" +
				"- 2026-01-01T00:00:05Z T-1 p1: no output for 20m\n" +
				"Diffstat:\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got bytes.Buffer
			if err := report.Summary(&got, task, nil, nil, nil, "", tc.decisions); err != nil {
				t.Fatal(err)
			}
			if got.String() != tc.want {
				t.Fatalf("summary:\n%s\nwant:\n%s", got.String(), tc.want)
			}
			if tc.decisions == nil && strings.Contains(got.String(), "Watchdog decisions:") {
				t.Fatalf("summary has a block without a decision:\n%s", got.String())
			}
		})
	}
}

// TestSummaryStripsMarkersFromEveryPrintedWatchdogLine runs Summary over REAL
// ledger events, the way Show does: the legacy "Watchdog:" lines and the
// decision block must both print without [fp:...], [run:...] or [dry-run].
func TestSummaryStripsMarkersFromEveryPrintedWatchdogLine(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	task, err := l.NewTask("Markers", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	rows := []struct{ kind, line string }{
		{"watchdog", "gap 5m0s [run:3] [dry-run]"},
		{"watchdog", "nudge p1 you went idle [run:3] [dry-run]"},
		{"watchdog", "manager-nudge m1 what next? [run:3]"},
		{"watchdog", "decide p1: folder-trust: yes by rules [fp:0123456789abcdef] [run:3]"},
		{"escalate", "T-1 p1: no output for 20m [run:3]"},
	}
	for _, r := range rows {
		if err := l.AddEvent(task, r.kind, r.line); err != nil {
			t.Fatalf("AddEvent: %v", err)
		}
	}
	events, err := l.Events(task)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	var got bytes.Buffer
	if err := report.Summary(&got, ledger.Task{ID: task, Title: "Markers", Tier: "one-shot", Status: "done"}, nil, events, nil, "", watchdog.DecisionLines(events)); err != nil {
		t.Fatalf("Summary: %v", err)
	}
	out := got.String()
	for _, marker := range []string{watchdog.DryRunMarker, "[fp:", "[run:3]"} {
		if strings.Contains(out, marker) {
			t.Fatalf("summary leaks %q:\n%s", marker, out)
		}
	}
	for _, want := range []string{
		"Watchdog: gap 5m0s\n",
		"Watchdog: nudge p1 you went idle\n",
		"Watchdog: manager-nudge m1 what next?\n",
		"Watchdog: decide p1: folder-trust: yes by rules\n",
		"Watchdog decisions:\n",
		"- " + events[1].Time + " nudge p1 you went idle\n",
		"- " + events[2].Time + " manager-nudge m1 what next?\n",
		"- " + events[3].Time + " decide p1: folder-trust: yes by rules\n",
		"- " + events[4].Time + " T-1 p1: no output for 20m\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("summary lacks %q:\n%s", want, out)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "- ") && strings.Contains(line, "gap ") {
			t.Errorf("a gap row is not a decision: %q", line)
		}
	}
}
