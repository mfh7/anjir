package app_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// applyAdd is a diff block that adds added.txt with one line.
const applyAdd = "```diff\ndiff --git a/added.txt b/added.txt\nnew file mode 100644\n--- /dev/null\n" +
	"+++ b/added.txt\n@@ -0,0 +1 @@\n+added\n```\n"

// applyMissing is a diff block that changes a file the base branch lacks.
const applyMissing = "```diff\ndiff --git a/missing.txt b/missing.txt\n--- a/missing.txt\n" +
	"+++ b/missing.txt\n@@ -1 +1 @@\n-old\n+new\n```\n"

// applyCheck runs BriefCheck on a fresh repository whose project runs testCmd,
// with block below the brief's launch line, and returns the apply lines as
// "tag text" and the repository.
func applyCheck(t *testing.T, testCmd, block string) ([]string, string) {
	t.Helper()
	repo := initRepo(t)
	writeProject(t, repo, testCmd, t.TempDir())
	commitAll(t, repo, "project")
	text, launch := pinBrief("", "", "--scope added.txt")
	rep, err := app.BriefCheck(repo, append(text, block...), launchReturning(app.BriefLaunch{
		Line: launch, Scope: []string{"added.txt"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	var out []string
	for _, l := range rep.Lines {
		if strings.HasPrefix(l.Text, "apply: ") {
			out = append(out, l.Tag+" "+l.Text)
		}
	}
	return out, repo
}

// TestBriefCheckApplyPasses: a block that applies and a test_cmd that passes
// in the worktree with it are one ok line; the worktree, its branch and every
// change are gone afterwards.
func TestBriefCheckApplyPasses(t *testing.T) {
	lines, repo := applyCheck(t, "grep -qx added added.txt", applyAdd)
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "ok apply: the diff block applies to main and test_cmd passes (") {
		t.Fatalf("apply lines = %q, want one ok line", lines)
	}
	if got := git(t, repo, "worktree", "list", "--porcelain"); strings.Count(got, "worktree ") != 1 {
		t.Errorf("worktree list = %q, want the checkout only", got)
	}
	if got := git(t, repo, "branch", "--list", "anjir2/*"); got != "" {
		t.Errorf("branches left = %q, want none", got)
	}
	if got := git(t, repo, "status", "--porcelain"); got != "" {
		t.Errorf("status = %q, want a clean checkout", got)
	}
}

// TestBriefCheckApplyFindings: a test_cmd that fails names its exit status and
// the log that holds its whole output, stdout and stderr; a block that does
// not apply names the base; a brief with no block is one skip line.
func TestBriefCheckApplyFindings(t *testing.T) {
	lines, repo := applyCheck(t, "echo one; echo boom >&2; exit 3", applyAdd)
	prefix := "FAIL apply: test_cmd fails on main with the diff block: exit status 3 (output in "
	if len(lines) != 1 || !strings.HasPrefix(lines[0], prefix) || !strings.HasSuffix(lines[0], ".log)") {
		t.Fatalf("failing test_cmd: apply lines = %q, want one finding that names the log", lines)
	}
	logPath := strings.TrimSuffix(strings.TrimPrefix(lines[0], prefix), ")")
	if data, err := os.ReadFile(logPath); err != nil || string(data) != "one\nboom\n" {
		t.Errorf("log %s = %q, %v; want both output lines", logPath, data, err)
	}
	if rel, err := filepath.Rel(repo, logPath); err == nil && !strings.HasPrefix(rel, "..") {
		t.Errorf("log %s is inside the repository", logPath)
	}
	if got := git(t, repo, "branch", "--list", "anjir2/*"); got != "" {
		t.Errorf("branches left after a failed test_cmd = %q, want none", got)
	}
	lines, _ = applyCheck(t, "true", applyMissing)
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "FAIL apply: the diff block does not apply to main: ") {
		t.Errorf("missing file: apply lines = %q, want one does-not-apply finding", lines)
	}
	lines, _ = applyCheck(t, "true", "")
	if want := []string{"skip apply: no diff block"}; !slices.Equal(lines, want) {
		t.Errorf("no block: apply lines = %q, want %q", lines, want)
	}
}

// TestBriefCheckApplyAddFails: a worktree add that git registers and then
// fails (a post-checkout hook that exits 1) is one finding, and the worktree
// and its branch are removed all the same.
func TestBriefCheckApplyAddFails(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	commitAll(t, repo, "project")
	hooks := t.TempDir()
	if err := os.WriteFile(filepath.Join(hooks, "post-checkout"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "config", "core.hooksPath", hooks)
	text, launch := pinBrief("", "", "--scope added.txt")
	rep, err := app.BriefCheck(repo, append(text, applyAdd...), launchReturning(app.BriefLaunch{
		Line: launch, Scope: []string{"added.txt"},
	}))
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	var lines []string
	for _, l := range rep.Lines {
		if strings.HasPrefix(l.Text, "apply: ") {
			lines = append(lines, l.Tag+" "+l.Text)
		}
	}
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "FAIL apply: add a worktree of main: ") {
		t.Fatalf("apply lines = %q, want one add-a-worktree finding", lines)
	}
	if got := git(t, repo, "worktree", "list", "--porcelain"); strings.Count(got, "worktree ") != 1 {
		t.Errorf("worktree list = %q, want the checkout only", got)
	}
	if got := git(t, repo, "branch", "--list", "anjir2/*"); got != "" {
		t.Errorf("branches left = %q, want none", got)
	}
}
