package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestLiveClaudeSession reads a real Claude Code session on this machine for the repository this package
// lives in. It is skipped unless ANJIR_LIVE_USAGE=1 is set.
func TestLiveClaudeSession(t *testing.T) {
	if os.Getenv("ANJIR_LIVE_USAGE") != "1" {
		t.Skip("set ANJIR_LIVE_USAGE=1 to read a real session on this machine")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Locator{}.Measure("claude", root, time.Unix(0, 0), time.Now().Add(24*time.Hour))
	if err != nil {
		t.Fatalf("Measure on the real home: %v", err)
	}
	if got.Calls <= 0 {
		t.Fatalf("Calls = %d for %s, want more than 0; is there a Claude Code session for this directory?", got.Calls, root)
	}
	t.Logf("live claude usage for %s: %+v", root, got)
}
