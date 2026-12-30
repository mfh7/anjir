package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestWatchdogLogPathUnderAnjir2Root(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	got, err := watchdogLogPath(t.TempDir())
	if err != nil {
		t.Fatalf("watchdogLogPath: %v", err)
	}
	if want := filepath.Join(home, ".anjir2", "logs") + string(filepath.Separator); !strings.HasPrefix(got, want) {
		t.Fatalf("log path = %q, want under %q", got, want)
	}
}

// A task stored under an old-style root keeps that path; a task with no stored
// path falls back to WorktreesDir/<id>.
func TestTaskWorktreeDirUsesStoredPath(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	l := boardTestLedger(t)
	p := config.Project{WorktreesDir: filepath.Join(home, ".anjir2", "worktrees", "x")}

	stored, err := l.NewTask("old", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	old := filepath.Join(home, ".anjir", "worktrees", "x", stored)
	if err := l.SetTaskRequest(stored, "{}", old); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	if got := taskWorktreeDir(l, p, stored); got != old {
		t.Fatalf("stored task dir = %q, want %q", got, old)
	}

	bare, err := l.NewTask("bare", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if got, want := taskWorktreeDir(l, p, bare), filepath.Join(p.WorktreesDir, bare); got != want {
		t.Fatalf("fallback dir = %q, want %q", got, want)
	}
}
