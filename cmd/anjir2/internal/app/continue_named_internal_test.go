package app

import (
	"bytes"
	"context"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// TestContinueOptionsNamedOnlyWhenKept: the continue options name the lane only
// when the resolved reviewer keeps the flags' harness and model; a quota
// fallback lane is not named.
func TestContinueOptionsNamedOnlyWhenKept(t *testing.T) {
	id, h := continueZeroEnv(t)

	t.Run("the kept lane is named", func(t *testing.T) {
		var stderr bytes.Buffer
		a := New(Opts{Decision: "D-1", Stderr: &stderr, Quota: newQuotaTable(map[string]int{"pi/m3": 80}, nil)})

		opts, err := a.continueOptions(context.Background(), h, config.Project{}, id, flow.Lane{Harness: "pi", Model: "m3"})
		if err != nil {
			t.Fatalf("continueOptions: %v", err)
		}
		if opts.Named != "pi/m3" || opts.Decision != "D-1" {
			t.Fatalf("named = %q by %q, want pi/m3 by D-1", opts.Named, opts.Decision)
		}
	})

	t.Run("a fallback lane is not named", func(t *testing.T) {
		var stderr bytes.Buffer
		a := New(Opts{Decision: "D-1", Stderr: &stderr, Quota: newQuotaTable(map[string]int{"pi/m3": 0, "codex/m4": 80}, nil)})
		p := config.Project{Roster: []config.Lane{{Harness: "codex", Model: "m4"}}}

		opts, err := a.continueOptions(context.Background(), h, p, id, flow.Lane{Harness: "pi", Model: "m3"})
		if err != nil {
			t.Fatalf("continueOptions with a fallback: %v", err)
		}
		if opts.Reviewer.Harness != "codex" || opts.Reviewer.Model != "m4" {
			t.Fatalf("reviewer = %s/%s, want codex/m4", opts.Reviewer.Harness, opts.Reviewer.Model)
		}
		if opts.Named != "" {
			t.Fatalf("named = %q, want none: the lane is a quota fallback", opts.Named)
		}
	})
}
