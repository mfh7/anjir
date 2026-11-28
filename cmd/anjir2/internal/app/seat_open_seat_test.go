package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// TestSeatOpenDecisionNamesSeat: seat open refuses a doc-reviewer lane whose
// decision does not name doc-reviewer; one that does passes the decision check
// and fails only at the next step, the prompt file read.
func TestSeatOpenDecisionNamesSeat(t *testing.T) {
	for _, tc := range []struct {
		name, answer, want string
	}{
		{"names no seat", "review on pi m-rev", "does not name seat doc-reviewer"},
		{"names the seat", "doc-reviewer: review on pi m-rev", "seat open: read the prompt file: open /nonexistent/prompt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _, repo := readyRepo(t)
			l := openLedger(t, repo)
			id := handTaskIn(t, l, "stopped")
			if err := l.SetTaskRequest(id, `{"Seat":"doc-writer"}`, t.TempDir()); err != nil {
				t.Fatal(err)
			}
			if _, err := l.AddDecision("lane?", tc.answer, "user", ""); err != nil {
				t.Fatal(err)
			}
			err := a.SeatOpen(context.Background(), repo, app.SeatOpenRequest{Task: "T-1", Seat: "doc-reviewer",
				Harness: "pi", Model: "m-rev", Decision: "D-1", PromptFile: "/nonexistent/prompt"})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}
