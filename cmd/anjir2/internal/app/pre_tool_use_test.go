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

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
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

// busyLedger is sessionLedger with one open task, so the manager's menu is
// denied.
func busyLedger(t *testing.T) string {
	t.Helper()
	repo := sessionLedger(t, sessionSettings())
	withLedger(t, repo, func(l *ledger.Ledger) {
		if _, err := l.NewTask("running work", "one-shot", ""); err != nil {
			t.Fatalf("new task: %v", err)
		}
	})
	return repo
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

// TestPreToolUseDeniesManagerMenu: the manager seat of a repository with an open
// task gets exactly the deny JSON and a newline, and the reason reads back as
// the constant.
func TestPreToolUseDeniesManagerMenu(t *testing.T) {
	repo := busyLedger(t)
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
	repo := busyLedger(t)
	r := &paneListRunner{out: paneListWith("mgr-pane", "sess-1")}
	out, err := runPreToolUse(t, repo, "arch-pane", preToolUseStdin("AskUserQuestion", "sess-1"), r)
	if err != nil {
		t.Fatalf("PreToolUseDecision: %v", err)
	}
	if want := denyLine(t); out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
}

// TestPreToolUseDeniesArchitectMenuWhileBusy: while a task runs the architect's
// menu is denied with its own reason, which names the ledger and the manager.
func TestPreToolUseDeniesArchitectMenuWhileBusy(t *testing.T) {
	out, err := runPreToolUse(t, busyLedger(t), "arch-pane", preToolUseStdin("AskUserQuestion", ""), nil)
	if err != nil {
		t.Fatalf("PreToolUseDecision: %v", err)
	}
	var got preToolUseOutput
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if got.HookSpecificOutput.PermissionDecision != "deny" {
		t.Errorf("permissionDecision = %q, want deny", got.HookSpecificOutput.PermissionDecision)
	}
	reason := got.HookSpecificOutput.PermissionDecisionReason
	for _, want := range []string{"the architect seat does not open a menu", "anjir2 decision ls", "--open", "anjir2 say --to manager"} {
		if !strings.Contains(reason, want) {
			t.Errorf("reason lacks %q: %s", want, reason)
		}
	}
}

// TestPreToolUseAllowsArchitect: the architect seat is allowed while nothing
// runs.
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
	repo := busyLedger(t)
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

// TestPreToolUseManagerMenuOnlyWhileBusy: the manager's menu is denied while a
// task is open, working or in review, or while a wait-until mark is ahead, and
// allowed when everything is idle: no task, only stopped, ready, done or closed
// tasks, a mark that has passed, or a mark that does not parse.
func TestPreToolUseManagerMenuOnlyWhileBusy(t *testing.T) {
	menu := preToolUseStdin("AskUserQuestion", "")
	ahead := board.WaitUntilValue(time.Now().Add(time.Hour), "wait for the reset")
	passed := board.WaitUntilValue(time.Now().Add(-time.Minute), "wait for the reset")
	for _, tc := range []struct {
		name     string
		statuses []string
		mark     string
		deny     bool
	}{
		{"no task", nil, "", false},
		{"open", []string{"open"}, "", true},
		{"working", []string{"done", "working"}, "", true},
		{"review", []string{"review"}, "", true},
		{"stopped", []string{"stopped"}, "", false},
		{"ready, done and closed", []string{"ready", "done", "closed"}, "", false},
		{"mark ahead", []string{"done"}, ahead, true},
		{"mark passed", nil, passed, false},
		{"mark unparsable", nil, "soon", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := sessionLedger(t, sessionSettings())
			withLedger(t, repo, func(l *ledger.Ledger) {
				for _, status := range tc.statuses {
					id, err := l.NewTask("task "+status, "one-shot", "")
					if err != nil {
						t.Fatalf("new task: %v", err)
					}
					if err := l.SetStatus(id, status); err != nil {
						t.Fatalf("set status %s: %v", status, err)
					}
				}
				if tc.mark != "" {
					if err := l.SetSetting(board.WaitUntilKey("manager"), tc.mark); err != nil {
						t.Fatalf("set mark: %v", err)
					}
				}
			})
			out, err := runPreToolUse(t, repo, "mgr-pane", menu, nil)
			if err != nil {
				t.Fatalf("PreToolUseDecision: %v", err)
			}
			want := ""
			if tc.deny {
				want = denyLine(t)
			}
			if out != want {
				t.Errorf("output = %q, want %q", out, want)
			}
		})
	}
}
