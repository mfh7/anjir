package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestCmdQueueRetireUsage: a form the command cannot read gives the usage line
// and reads nothing.
func TestCmdQueueRetireUsage(t *testing.T) {
	tests := [][]string{
		nil,
		{"list"},
		{"retire", "--ids", "5"},
		{"retire", "--ids", "3-1"},
		{"retire", "--ids", "1-2", "--decision", "D-1"},
		{"retire", "--ids", "1-2", "--reason", "stale"},
		{"retire", "--ids", "1-2", "--reason", "stale", "--dry-run"},
	}
	for _, args := range tests {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var out bytes.Buffer
			err := runQueue(args, &out)
			if err == nil || err.Error() != queueRetireUsage {
				t.Fatalf("runQueue(%q) = %v, want the usage line", args, err)
			}
			if out.Len() != 0 {
				t.Errorf("runQueue(%q) wrote %q, want nothing", args, out.String())
			}
		})
	}
}

// TestCmdQueueExists: the command table carries the queue command, so the
// binary dispatches it.
func TestCmdQueueExists(t *testing.T) {
	if commands["queue"] == nil {
		t.Fatal("the command table has no queue command")
	}
}
