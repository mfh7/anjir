package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// preToolUseStdin is the hook JSON of a call of the pick-list question tool.
func preToolUseStdin(tool, session string) string {
	return `{"session_id":"` + session + `","hook_event_name":"PreToolUse","tool_name":"` + tool + `"}`
}

// runPreToolUse runs PreToolUseDecision for the pane and the hook JSON, and
// returns what was printed and the error.
func runPreToolUse(t *testing.T, repo, pane, stdin string, r *paneListRunner) (string, error) {
	t.Helper()
	t.Setenv("HERDR_PANE_ID", pane)
	var out bytes.Buffer
	err := New(Opts{Herdr: r}).PreToolUseDecision(context.Background(), repo, strings.NewReader(stdin), &out)
	return out.String(), err
}

// denyLine is the exact line the manager seat gets back.
func denyLine(t *testing.T) string {
	t.Helper()
	return `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":` +
		string(mustJSON(t, preToolUseDenyReason)) + "}}\n"
}

// mustJSON encodes s as a JSON string.
func mustJSON(t *testing.T, s string) []byte {
	t.Helper()
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("encode %q: %v", s, err)
	}
	return data
}

// TestPreToolUseDeniesManagerMenu: the manager seat gets exactly the deny JSON
// and a newline, and the reason reads back as the constant.
func TestPreToolUseDeniesManagerMenu(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	out, err := runPreToolUse(t, repo, "mgr-pane", preToolUseStdin("AskUserQuestion", ""), nil)
	if err != nil {
		t.Fatalf("PreToolUseDecision: %v", err)
	}
	if want := denyLine(t); out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
	if !strings.HasSuffix(out, "\n") || strings.Count(out, "\n") != 1 {
		t.Errorf("output is not one line: %q", out)
	}
	var got preToolUseOutput
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if got.HookSpecificOutput.HookEventName != "PreToolUse" {
		t.Errorf("hookEventName = %q, want PreToolUse", got.HookSpecificOutput.HookEventName)
	}
	if got.HookSpecificOutput.PermissionDecision != "deny" {
		t.Errorf("permissionDecision = %q, want deny", got.HookSpecificOutput.PermissionDecision)
	}
	if got.HookSpecificOutput.PermissionDecisionReason != preToolUseDenyReason {
		t.Errorf("reason = %q, want %q", got.HookSpecificOutput.PermissionDecisionReason, preToolUseDenyReason)
	}
}

// TestPreToolUseDeniesManagerMenuFromHerdr: herdr names the manager pane while
// the environment holds another one: the herdr pane decides, so the deny comes.
func TestPreToolUseDeniesManagerMenuFromHerdr(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	r := &paneListRunner{out: paneListWith("mgr-pane", "sess-1")}
	out, err := runPreToolUse(t, repo, "arch-pane", preToolUseStdin("AskUserQuestion", "sess-1"), r)
	if err != nil {
		t.Fatalf("PreToolUseDecision: %v", err)
	}
	if want := denyLine(t); out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
}

// TestPreToolUseAllowsArchitect: the architect seat is always allowed.
func TestPreToolUseAllowsArchitect(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	out, err := runPreToolUse(t, repo, "arch-pane", preToolUseStdin("AskUserQuestion", ""), nil)
	if err != nil || out != "" {
		t.Fatalf("out = %q, err = %v; want nothing", out, err)
	}
}

// TestPreToolUseAllowsOtherPane: a pane that is neither seat is allowed.
func TestPreToolUseAllowsOtherPane(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	out, err := runPreToolUse(t, repo, "w8:pOTHER", preToolUseStdin("AskUserQuestion", ""), nil)
	if err != nil || out != "" {
		t.Fatalf("out = %q, err = %v; want nothing", out, err)
	}
}

// TestPreToolUseAllowsOtherTool: a manager pane with another tool is allowed:
// the guard covers the pick-list menu only.
func TestPreToolUseAllowsOtherTool(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	for _, tool := range []string{"Bash", "Read", "askuserquestion", ""} {
		out, err := runPreToolUse(t, repo, "mgr-pane", preToolUseStdin(tool, ""), nil)
		if err != nil || out != "" {
			t.Errorf("tool %q: out = %q, err = %v; want nothing", tool, out, err)
		}
	}
}

// TestPreToolUseFailsOpen: every case that is not a proven manager seat prints
// nothing and returns nil.
func TestPreToolUseFailsOpen(t *testing.T) {
	menu := preToolUseStdin("AskUserQuestion", "")
	empty := t.TempDir()
	for _, tc := range []struct {
		name  string
		repo  string
		pane  string
		stdin string
	}{
		{"no ledger", empty, "mgr-pane", menu},
		{"unparsable stdin", sessionLedger(t, sessionSettings()), "mgr-pane", "not json"},
		{"empty stdin", sessionLedger(t, sessionSettings()), "mgr-pane", ""},
		{"empty session and no pane id", sessionLedger(t, sessionSettings()), "", preToolUseStdin("AskUserQuestion", "")},
		{"empty repository", "", "mgr-pane", menu},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runPreToolUse(t, tc.repo, tc.pane, tc.stdin, nil)
			if err != nil || out != "" {
				t.Errorf("out = %q, err = %v; want nothing", out, err)
			}
		})
	}
}

// TestPreToolUseWritesNothing: the guard reads the ledger and leaves it byte for
// byte, and a repository without a ledger gets none.
func TestPreToolUseWritesNothing(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	path := filepath.Join(repo, ".anjir2", "ledger.db")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat ledger: %v", err)
	}
	// A modtime far in the past makes any write visible, even one within the
	// file system's timestamp granularity.
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	fi, err = os.Stat(path)
	if err != nil {
		t.Fatalf("stat ledger: %v", err)
	}
	out, err := runPreToolUse(t, repo, "mgr-pane", preToolUseStdin("AskUserQuestion", ""), nil)
	if err != nil || out == "" {
		t.Fatalf("out = %q, err = %v; want the deny", out, err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Error("the ledger bytes changed")
	}
	fiAfter, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat ledger: %v", err)
	}
	if !fiAfter.ModTime().Equal(fi.ModTime()) {
		t.Errorf("ledger modtime = %v, want %v", fiAfter.ModTime(), fi.ModTime())
	}

	// A repository without a ledger gets none, not even the folder.
	bare := t.TempDir()
	if out, err := runPreToolUse(t, bare, "mgr-pane", preToolUseStdin("AskUserQuestion", ""), nil); err != nil || out != "" {
		t.Errorf("no ledger: out = %q, err = %v; want nothing", out, err)
	}
	if _, err := os.Stat(filepath.Join(bare, ".anjir2")); !os.IsNotExist(err) {
		t.Errorf("a ledger folder was created: %v", err)
	}
}
