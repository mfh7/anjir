package view

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOnceNoLedger: one frame of an empty repository, no escape codes.
func TestOnceNoLedger(t *testing.T) {
	repo := t.TempDir()
	var out bytes.Buffer
	if err := Once(repo, &out, 200, 24); err != nil {
		t.Fatalf("Once: %v", err)
	}
	if !strings.Contains(out.String(), "no anjir2 tasks yet in "+repo) {
		t.Errorf("frame:\n%s", out.String())
	}
	if strings.Contains(out.String(), "\x1b") {
		t.Error("--once frame has escape codes")
	}
}

// TestOnceUnreadableLedger: a file that is not a ledger is shown in the frame
// and returned as an error.
func TestOnceUnreadableLedger(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "ledger.db"), []byte("not a database at all, just text padding padding padding"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := Once(repo, &out, 80, 24)
	if err == nil {
		t.Fatal("Once on a non-ledger file: no error")
	}
	if !strings.Contains(out.String(), "error: ") {
		t.Errorf("frame has no error line:\n%s", out.String())
	}
}
