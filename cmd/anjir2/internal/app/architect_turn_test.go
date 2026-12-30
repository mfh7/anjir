package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// turnSettings writes settings into a fresh ledger under repo and closes it,
// so ForwardManagerTurn reads the file the way the hook finds it.
func turnSettings(t *testing.T, repo string, settings map[string]string) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	defer l.Close()
	for key, value := range settings {
		if err := l.SetSetting(key, value); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}
}

// turnInput is the Stop hook JSON Claude Code writes on stdin.
func turnInput(t *testing.T, active bool, message string) io.Reader {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"session_id":             "session-1",
		"transcript_path":        "/tmp/transcript.jsonl",
		"stop_hook_active":       active,
		"last_assistant_message": message,
	})
	if err != nil {
		t.Fatalf("marshal hook input: %v", err)
	}
	return bytes.NewReader(data)
}

// TestForwardManagerTurnSendsNothing: the hook returns nil and writes no ledger
// row for a valid turn, an empty stdin and a broken one, with the architect
// and manager panes set.
func TestForwardManagerTurnSendsNothing(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	inputs := map[string]io.Reader{
		"valid":  turnInput(t, false, "first line\nsecond line"),
		"empty":  strings.NewReader(""),
		"broken": strings.NewReader("{not json"),
		"large":  bytes.NewReader(bytes.Repeat([]byte("a"), 3<<19)),
	}
	for name, stdin := range inputs {
		t.Run(name, func(t *testing.T) {
			repo := t.TempDir()
			turnSettings(t, repo, map[string]string{architectPaneKey: "arch-pane", managerPaneKey: "mgr-pane"})
			t.Setenv("HERDR_PANE_ID", "mgr-pane")
			// A runner that fails the test on any herdr call: the hook sends nothing.
			a := New(Opts{Herdr: failRunner{t}})
			if err := a.ForwardManagerTurn(context.Background(), repo, stdin); err != nil {
				t.Fatalf("ForwardManagerTurn: %v", err)
			}
			l, err := ledger.OpenReadOnly(filepath.Join(repo, ".anjir2", "ledger.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			if id, err := l.MaxEventID(); err != nil || id != 0 {
				t.Errorf("max event id = %d, %v, want 0", id, err)
			}
		})
	}
}

// failRunner is a herdr runner that fails the test when it is called.
type failRunner struct{ t *testing.T }

func (f failRunner) Run(_ context.Context, args ...string) (string, error) {
	f.t.Errorf("herdr called with %v, want no call", args)
	return "", nil
}
