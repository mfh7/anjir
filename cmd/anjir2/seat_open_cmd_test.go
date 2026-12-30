package main

import (
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestSeatOpenUsage: the seat command needs the open subcommand, a task, a
// seat and a prompt file.
func TestSeatOpenUsage(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for _, args := range [][]string{{}, {"close"}, {"open"}, {"open", "T-1"}, {"open", "T-1", "--seat", "code-reviewer"}, {"open", "T-1", "--prompt-file", "p"}} {
		if err := cmdSeat(context.Background(), args); err == nil {
			t.Errorf("cmdSeat(%v) succeeded; want a usage error", args)
		}
	}
}

// TestParseSeatOpen: the flags reach the request, and the task is the only
// positional argument.
func TestParseSeatOpen(t *testing.T) {
	req, err := parseSeatOpen([]string{"T-7", "--seat", "code-reviewer", "--prompt-file", "/tmp/p", "--harness", "pi", "--model", "m1", "--effort", "low", "--decision", "D-9", "--no-watchdog"})
	if err != nil {
		t.Fatalf("parseSeatOpen: %v", err)
	}
	if req.Task != "T-7" || req.Seat != "code-reviewer" || req.PromptFile != "/tmp/p" || req.Harness != "pi" || req.Model != "m1" || req.Effort != "low" || req.Decision != "D-9" || !req.NoWatchdog {
		t.Fatalf("request = %+v", req)
	}
	if _, err := parseSeatOpen([]string{"T-7", "T-8", "--seat", "code-reviewer", "--prompt-file", "p"}); err == nil || !strings.Contains(err.Error(), "--seat") && !strings.Contains(err.Error(), "usage") {
		t.Fatalf("two tasks: error = %v, want usage", err)
	}
}
