package main

import (
	"context"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestSeatAnswerUsage: seat answer needs one task and exactly one of
// --allow-once and --deny, and an unknown subcommand of seat is a usage error.
func TestSeatAnswerUsage(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for _, args := range [][]string{
		{"answer"},
		{"answer", "T-1", "T-2", "--deny"},
		{"answer", "T-1"},
		{"answer", "T-1", "--allow-once", "--deny"},
		{"other", "T-1", "--deny"},
	} {
		if err := cmdSeat(context.Background(), args); err == nil {
			t.Errorf("cmdSeat(%v) succeeded; want a usage error", args)
		}
	}
}
