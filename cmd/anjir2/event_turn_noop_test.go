package main

import (
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestEventManagerTurnPrintsNothingExitsZero: with the real App the command
// exits 0 and prints nothing on stdout or stderr.
func TestEventManagerTurnPrintsNothingExitsZero(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	t.Chdir(initRepo(t))

	var code int
	stdout, stderr := capture(t, func() { code = execute([]string{"event", "manager-turn"}) })
	if code != 0 || stdout != "" || stderr != "" {
		t.Errorf("code = %d, stdout = %q, stderr = %q; want 0 and nothing", code, stdout, stderr)
	}
}
