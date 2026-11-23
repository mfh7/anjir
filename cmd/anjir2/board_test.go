package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestBoardOnceRealLedger: --once prints one frame of a ledger written by the
// ledger package: the tickets box with the task, its seat and runtime on the
// now row, and no escape codes.
func TestBoardOnceRealLedger(t *testing.T) {
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := l.NewTask("add the board", "one-shot", "t/1-board")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.StartRun(id, "code-writer", "pi", "qwen", "p1", ""); err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(id, "dispatch", "started in the worktree"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "working"); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	// The temporary repository path is long; a wide frame keeps it whole.
	t.Setenv("COLUMNS", "300")
	t.Setenv("LINES", "40")
	t.Setenv("HERDR_PANE_ID", "")
	var out bytes.Buffer
	if err := runBoard([]string{"--repo", repo, "--once"}, &out); err != nil {
		t.Fatalf("runBoard: %v", err)
	}
	frame := out.String()
	for _, want := range []string{
		"ʕ•ᴥ•ʔ AnjiR! " + filepath.Base(repo),
		"╭─ tickets · 1 open",
		"▸ T-1   add the board",
		"now   code-writer · pi qwen",
		" NEEDS YOU 0 ",
		"▸ 1 running",
		" ↑↓ select",
	} {
		if !strings.Contains(frame, want) {
			t.Errorf("frame lacks %q:\n%s", want, frame)
		}
	}
	if strings.Contains(frame, "\x1b") {
		t.Error("--once frame has escape codes")
	}
}

// TestBoardArgs: the board takes flags and no positional argument.
func TestBoardArgs(t *testing.T) {
	var out bytes.Buffer
	err := runBoard([]string{"extra"}, &out)
	if err == nil || !strings.Contains(err.Error(), "usage: anjir2 board") {
		t.Errorf("positional argument: error = %v, want the usage line", err)
	}
}

// TestUsageMentionsBoard: the usage text lists the board command.
func TestUsageMentionsBoard(t *testing.T) {
	if !strings.Contains(usage, "board [--repo DIR] [--once]") {
		t.Errorf("usage lacks the board command:\n%s", usage)
	}
}

// TestBoardOnceWithoutHerdr: --once works with no herdr. PATH is an empty
// directory, so the herdr CLI cannot be found (herdr.NewRunner("") looks up
// "herdr" on the PATH); the test binary also refuses the real herdr. The
// manager and architect panes are set, so the probe is asked and fails, and
// the frame still shows the task.
func TestBoardOnceWithoutHerdr(t *testing.T) {
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.NewTask("no herdr here", "one-shot", "t/1-no-herdr"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("manager.pane", "m1"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("architect.pane", "a1"); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", t.TempDir())
	t.Setenv("COLUMNS", "300")
	t.Setenv("LINES", "40")
	t.Setenv("HERDR_PANE_ID", "")
	var out bytes.Buffer
	if err := runBoard([]string{"--repo", repo, "--once"}, &out); err != nil {
		t.Fatalf("runBoard without herdr: %v", err)
	}
	if !strings.Contains(out.String(), "no herdr here") {
		t.Errorf("frame lacks the task:\n%s", out.String())
	}
}
