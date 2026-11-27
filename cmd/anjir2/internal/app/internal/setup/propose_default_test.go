package setup

import (
	"context"
	"testing"

	"github.com/mfh7/anjir/v2/internal/harness"
)

// TestDefaultTableProposesSonnetWriter: with the built-in harness table, init
// proposes claude/sonnet for the writer and claude/opus for the reviewer, never
// the costliest alias fable, whether claude is found alone or with pi.
func TestDefaultTableProposesSonnetWriter(t *testing.T) {
	isolateHome(t)
	table, err := harness.Load("")
	if err != nil {
		t.Fatalf("harness.Load: %v", err)
	}
	for name, present := range map[string][]string{
		"claude alone":  {"claude"},
		"claude and pi": {"claude", "pi"},
	} {
		t.Run(name, func(t *testing.T) {
			found := DetectHarnesses(context.Background(), table, lookIn(present...), runWith(nil))
			w, ok := ProposeWriter(found, seatWriter)
			if !ok || w.Harness != "claude" || w.Model != "sonnet" {
				t.Fatalf("writer = %+v, %v; want claude/sonnet", w, ok)
			}
			r, ok := ProposeReviewer(found, w.Lane(), seatReviewer)
			if !ok || r.Harness != "claude" || r.Model != "opus" {
				t.Fatalf("reviewer = %+v, %v; want claude/opus", r, ok)
			}
		})
	}
}
