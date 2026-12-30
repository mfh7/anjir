package loop

import (
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// A task stored under an old-style root keeps its stored worktree; a task with
// none stored gets <worktrees>/<task>; an unknown worktrees dir gives "".
func TestTaskWorktreeUsesStoredPath(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	newRoot := filepath.Join(home, ".anjir2", "worktrees", "x")
	old := filepath.Join(home, ".anjir", "worktrees", "x", "T-1")

	stored, err := l.NewTask("old", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.SetTaskRequest(stored, "{}", old); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	bare, err := l.NewTask("bare", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}

	runs := ledgerRuns{l: l, worktrees: newRoot}
	if got := runs.taskWorktree(stored); got != old {
		t.Fatalf("stored task = %q, want %q", got, old)
	}
	if got, want := runs.taskWorktree(bare), filepath.Join(newRoot, bare); got != want {
		t.Fatalf("task without stored path = %q, want %q", got, want)
	}
	if got := (ledgerRuns{l: l}).taskWorktree(stored); got != "" {
		t.Fatalf("no worktrees dir = %q, want empty", got)
	}
}
