package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestNoteDecisionCommand: the --decision form refuses a missing value, --none
// and a bad id; a good call prints what the next review reads.
func TestNoteDecisionCommand(t *testing.T) {
	repo := initRepo(t)
	t.Chdir(repo)
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	id, err := l.NewTask("Fix x", "reviewed", "t/1-fix-x")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	for range 2 {
		if _, err := l.AddDecision("Question?", "Answer.", "user", ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
	}
	l.Close()

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{id, "--decision"}, "usage: anjir2 note"},
		{[]string{id, "--decision", "D-1", "--none"}, "usage: anjir2 note"},
		{[]string{id, "--decision", "D-0"}, `"D-0" is not a decision id like D-3`},
		{[]string{id, "--decision", "12"}, `"12" is not a decision id like D-3`},
	} {
		if err := cmdNote(context.Background(), c.args); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("cmdNote(%v) error = %v, want one containing %q", c.args, err, c.want)
		}
	}
	out := captureStdout(t, func() {
		if err := cmdNote(context.Background(), []string{id, "--decision", "D-1,D-2", "--from", "user"}); err != nil {
			t.Fatalf("cmdNote: %v", err)
		}
	})
	want := "note: the next review of T-1 reads D-1, D-2; a review that already runs does not\n"
	if out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
}
