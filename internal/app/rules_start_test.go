package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/rules"
)

// rulesHome points HOME at a fresh temp directory and returns the user rules
// store.
func rulesHome(t *testing.T) *rules.Store {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	s, err := rules.NewStore()
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return s
}

// TestSessionStartRulesNotice: session start adds one line for a difference and
// for a broken file, nothing when they agree or the file is missing, and never
// fails.
func TestSessionStartRulesNotice(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	s := rulesHome(t)
	if _, err := s.Add(rules.Rule{ID: "a", Seats: rules.AllSeats(), Words: "one"}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start: %v", err)
	}
	if strings.Contains(out, "rules:") {
		t.Fatalf("session start printed a rules line when they agree:\n%s", out)
	}

	fileRules, err := rules.LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	a := fileRules["a"]
	a.Words = "hand edit"
	fileRules["a"] = a
	if err := rules.WriteFile(s.File, fileRules); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	out, err = runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start with a difference: %v", err)
	}
	if !strings.Contains(out, "rules: 1 difference") || !strings.Contains(out, "anjir2 rule ls") {
		t.Fatalf("session start did not name the difference:\n%s", out)
	}

	if err := os.WriteFile(s.File, []byte("not toml ["), 0o600); err != nil {
		t.Fatalf("write broken file: %v", err)
	}
	out, err = runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start with a broken file: %v", err)
	}
	if !strings.Contains(out, "does not parse") || !strings.Contains(out, "anjir2 rule ls") {
		t.Fatalf("session start did not name the broken file:\n%s", out)
	}

	// A fresh HOME has no rules file: no line, no error.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	out, err = runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start with no rules file: %v", err)
	}
	if strings.Contains(out, "rules:") {
		t.Fatalf("session start printed a rules line with no rules file:\n%s", out)
	}
}
