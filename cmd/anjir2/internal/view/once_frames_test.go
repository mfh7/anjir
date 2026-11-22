package view

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestOnceShowsActor: anjir2 board --once writes the actor name of a running
// run on the task's "now" row in the tickets box, with no escape codes.
func TestOnceShowsActor(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	toml := "test_cmd = \"go test ./...\"\n\n[[actors]]\nname = \"ada\"\nmodel = \"qwen\"\nworkstations = [\"pi\"]\n"
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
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
	if err := l.SetStatus(id, "working"); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := OnceWith(repo, &out, 100, 40, nil); err != nil {
		t.Fatalf("OnceWith: %v", err)
	}
	if strings.Contains(out.String(), "\x1b") {
		t.Errorf("--once output has escape codes: %q", out.String())
	}
	want := "now   code-writer ada · pi qwen"
	if !strings.Contains(out.String(), want) {
		t.Errorf("--once output lacks the actor's now row %q:\n%s", want, out.String())
	}
}

// TestOnceWritesThePane: --once inside herdr names its pane on the frame's last
// line, as the live board's footer does.
func TestOnceWritesThePane(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:p94")
	var out bytes.Buffer
	if err := OnceWith(t.TempDir(), &out, 200, 24, nil); err != nil {
		t.Fatalf("OnceWith: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	last := lines[len(lines)-1]
	if want := "board w8:p94 · 200×24"; !strings.HasSuffix(last, want) {
		t.Errorf("last line %q, want it to end with %q", last, want)
	}
}
