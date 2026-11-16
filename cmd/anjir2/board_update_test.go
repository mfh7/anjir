package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/exewatch"
)

// TestBoardUpdatedReexecFailurePrintsLine: a failed re-exec prints one line and
// exits 1; where a process cannot be replaced it prints the same line and exits 0.
func TestBoardUpdatedReexecFailurePrintsLine(t *testing.T) {
	var out bytes.Buffer
	code := boardReexec("/bin/anjir2", []string{"anjir2", "board"}, nil, func(string, []string, []string) error {
		return errors.New("exec: permission denied")
	}, &out)
	if code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	line := out.String()
	if strings.Count(line, "\n") != 1 || !strings.HasPrefix(line, "anjir2 was updated: restart the board (anjir2 board): ") {
		t.Errorf("stderr %q, want one line with the restart hint and the error", line)
	}
	if !strings.Contains(line, "permission denied") {
		t.Errorf("stderr %q lacks the exec error", line)
	}

	out.Reset()
	code = boardReexec("/bin/anjir2", nil, nil, func(string, []string, []string) error {
		return exewatch.ErrNoReexec
	}, &out)
	if code != 0 {
		t.Errorf("ErrNoReexec exit code %d, want 0", code)
	}
	if got, want := out.String(), "anjir2 was updated: restart the board (anjir2 board)\n"; got != want {
		t.Errorf("stderr %q, want %q", got, want)
	}
}
