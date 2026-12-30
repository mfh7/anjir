package watchdog

import (
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestRowEWriterSeatParity: a writer idle with its report filed is nudged the
// same way in the code-writer role and in another write seat (Writer set), and
// a run in a role that is neither is left alone.
func TestRowEWriterSeatParity(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	now := time.Date(2026, 11, 12, 14, 0, 0, 0, time.UTC)
	kind := func(role string, writer bool) string {
		run := Run{
			RunID: 1, Task: "T-1", Pane: "p1", Role: role, Writer: writer, Launched: true, HasAgent: true,
			Status: "idle", ReportFiled: true, LastOutput: now.Add(-20 * time.Minute), StartedAt: now.Add(-time.Hour),
		}
		for _, a := range Evaluate(Input{Now: now, StallAfter: 10 * time.Minute, Runs: []Run{run}}) {
			if a.Task == "T-1" {
				return a.Kind
			}
		}
		return "none"
	}
	want := kind("code-writer", true)
	if want != "nudge" {
		t.Fatalf("code-writer: %q, want nudge", want)
	}
	if got := kind("doc-writer", true); got != want {
		t.Errorf("doc-writer with Writer set: %q, want %q", got, want)
	}
	if got := kind("doc-writer", false); got == want {
		t.Errorf("a role that is not a writer got the writer row: %q", got)
	}
}
