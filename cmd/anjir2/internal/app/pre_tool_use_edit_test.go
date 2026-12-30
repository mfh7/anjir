package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// editStdin is the hook JSON of a file-editing tool call naming path under key.
func editStdin(t *testing.T, tool, key, path string) string {
	t.Helper()
	return `{"session_id":"","hook_event_name":"PreToolUse","tool_name":"` + tool +
		`","tool_input":{"` + key + `":` + string(mustJSON(t, path)) + `}}`
}

// gitRepoLedger is sessionLedger in a git repository with one commit and one
// linked worktree; it returns the repository and the worktree.
func gitRepoLedger(t *testing.T) (string, string) {
	t.Helper()
	repo := sessionLedger(t, sessionSettings())
	wt := filepath.Join(t.TempDir(), "T-1")
	for _, args := range [][]string{
		{"init", "-q"},
		{"-c", "user.email=a@b", "-c", "user.name=a", "commit", "-q", "--allow-empty", "-m", "base"},
		{"worktree", "add", "-q", wt},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return repo, wt
}

// editDenyLine is the exact line a refused manager edit gets back.
func editDenyLine(t *testing.T) string {
	t.Helper()
	return `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":` +
		string(mustJSON(t, preToolUseEditReason)) + "}}\n"
}

// TestPreToolUseDeniesManagerEdit: the manager seat's Edit, Write, MultiEdit
// and NotebookEdit calls into the repository, into a linked worktree, or
// through a symlink into either, get the edit deny, with no task running.
func TestPreToolUseDeniesManagerEdit(t *testing.T) {
	repo, wt := gitRepoLedger(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(repo, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	for _, tc := range []struct {
		name, tool, key, path string
	}{
		{"Edit in the repository", "Edit", "file_path", filepath.Join(repo, "main.go")},
		{"Write of a new file in a new folder", "Write", "file_path", filepath.Join(repo, "internal", "x", "new.go")},
		{"MultiEdit in the worktree", "MultiEdit", "file_path", filepath.Join(wt, "main.go")},
		{"NotebookEdit in the repository", "NotebookEdit", "notebook_path", filepath.Join(repo, "a.ipynb")},
		{"Edit through a symlink", "Edit", "file_path", filepath.Join(link, "main.go")},
		{"relative path", "Edit", "file_path", "main.go"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runPreToolUse(t, repo, "mgr-pane", editStdin(t, tc.tool, tc.key, tc.path), nil)
			if err != nil {
				t.Fatalf("PreToolUseDecision: %v", err)
			}
			if want := editDenyLine(t); out != want {
				t.Errorf("output = %q, want %q", out, want)
			}
		})
	}
}

// TestPreToolUseAllowsEditOutsideOrOtherSeat: a manager edit outside the
// repository and its worktrees, an edit of another seat, and every case the
// guard cannot prove print nothing.
func TestPreToolUseAllowsEditOutsideOrOtherSeat(t *testing.T) {
	repo, wt := gitRepoLedger(t)
	msgs := filepath.Join(t.TempDir(), "msgs", "brief.md")
	plain := sessionLedger(t, sessionSettings()) // a ledger outside any git repository
	for _, tc := range []struct {
		name, repo, pane, stdin string
	}{
		{"manager outside", repo, "mgr-pane", editStdin(t, "Write", "file_path", msgs)},
		{"manager next to the worktree", repo, "mgr-pane", editStdin(t, "Edit", "file_path", wt+"-other/main.go")},
		{"architect in the repository", repo, "arch-pane", editStdin(t, "Edit", "file_path", filepath.Join(repo, "main.go"))},
		{"other pane in the worktree", repo, "w8:pOTHER", editStdin(t, "Edit", "file_path", filepath.Join(wt, "main.go"))},
		{"no path", repo, "mgr-pane", `{"tool_name":"Edit","tool_input":{}}`},
		{"path is not a string", repo, "mgr-pane", `{"tool_name":"Edit","tool_input":{"file_path":7}}`},
		{"NotebookEdit with file_path only", repo, "mgr-pane", editStdin(t, "NotebookEdit", "file_path", filepath.Join(repo, "a.ipynb"))},
		{"not a git repository", plain, "mgr-pane", editStdin(t, "Edit", "file_path", filepath.Join(plain, "main.go"))},
		{"no ledger", t.TempDir(), "mgr-pane", editStdin(t, "Edit", "file_path", filepath.Join(repo, "main.go"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runPreToolUse(t, tc.repo, tc.pane, tc.stdin, nil)
			if err != nil || out != "" {
				t.Errorf("out = %q, err = %v; want nothing", out, err)
			}
		})
	}
}

// makeHalfWorktreeEntry writes a half-made .git/worktrees/half entry: its
// commondir is empty, as it is while another git process builds the entry.
func makeHalfWorktreeEntry(t *testing.T, repo string) string {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("rev-parse HEAD: %v", err)
	}
	dir := filepath.Join(repo, ".git", "worktrees", "half")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := []struct {
		name string
		body string
	}{
		{"locked", "locked\n"},
		{"gitdir", dir + "\n"},
		{"HEAD", strings.TrimSpace(string(out)) + "\n"},
		{"commondir", ""},
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.name), []byte(f.body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestPreToolUseDeniesManagerEditAfterHalfEntry: the manager's edit in the
// repository is denied once a half-made worktree entry is completed.
func TestPreToolUseDeniesManagerEditAfterHalfEntry(t *testing.T) {
	repo, _ := gitRepoLedger(t)
	half := makeHalfWorktreeEntry(t, repo)
	timer := time.AfterFunc(300*time.Millisecond, func() {
		_ = os.WriteFile(filepath.Join(half, "commondir"), []byte("../.."), 0o644)
	})
	defer timer.Stop()

	out, err := runPreToolUse(t, repo, "mgr-pane", editStdin(t, "Edit", "file_path", filepath.Join(repo, "main.go")), nil)
	if err != nil {
		t.Fatalf("PreToolUseDecision: %v", err)
	}
	if want := editDenyLine(t); out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
}
