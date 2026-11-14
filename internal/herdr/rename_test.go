package herdr

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// TestRename runs herdr pane rename with the pane and the label as one
// argument each, so the label reaches herdr unchanged.
func TestRename(t *testing.T) {
	c, f := newFake(t, reply{out: ""})
	if err := c.Rename(context.Background(), "w8:pG", "T-160 code-writer"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	want := []string{"pane", "rename", "w8:pG", "T-160 code-writer"}
	if len(f.calls) != 1 || !equalArgs(f.calls[0], want) {
		t.Fatalf("calls = %v, want one call %v", f.calls, want)
	}
}

// TestRenameRejectsEmptyPaneOrLabel checks that an empty pane or label is an
// error and runs no herdr command.
func TestRenameRejectsEmptyPaneOrLabel(t *testing.T) {
	for _, tc := range []struct {
		name, pane, label string
	}{
		{"empty pane", "", "board"},
		{"empty label", "w8:pG", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, f := newFake(t, reply{out: ""})
			if err := c.Rename(context.Background(), tc.pane, tc.label); err == nil {
				t.Fatal("Rename returned no error")
			}
			if len(f.calls) != 0 {
				t.Fatalf("ran %v, want no command", f.calls)
			}
		})
	}
}

// TestRenameWrapsRunnerError checks that a herdr failure comes back wrapped as
// pane rename, keeping the underlying error.
func TestRenameWrapsRunnerError(t *testing.T) {
	runErr := errors.New("pane not found")
	c, _ := newFake(t, reply{err: runErr})
	err := c.Rename(context.Background(), "w8:pG", "board")
	if err == nil || !strings.HasPrefix(err.Error(), "pane rename: ") || !errors.Is(err, runErr) {
		t.Fatalf("Rename error = %v, want pane rename wrapping %v", err, runErr)
	}
}
