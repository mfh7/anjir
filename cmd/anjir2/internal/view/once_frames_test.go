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
// run in the TEAM section, with no escape codes.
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
	want := "● code-writer    ada  pi / qwen  working  T-1"
	if !strings.Contains(out.String(), want) {
		t.Errorf("--once output lacks the actor row %q:\n%s", want, out.String())
	}
}
