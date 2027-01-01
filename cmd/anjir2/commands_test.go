package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// git runs git in the given directory and fails the test on error.
func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// isolateGitConfig sets up a hermetic git config for tests.
func isolateGitConfig(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")
}

// initRepo creates a real git repo with one commit on main.
func initRepo(t *testing.T) string {
	t.Helper()
	isolateGitConfig(t)
	t.Setenv("HERDR_PANE_ID", "")
	dir := t.TempDir()
	git(t, dir, "init", "-b", "main")
	git(t, dir, "config", "user.name", "Test")
	git(t, dir, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "base.txt")
	git(t, dir, "commit", "-m", "base")
	return dir
}

// writeProject writes .anjir2/project.toml with a fixed test command and worktrees directory.
func writeProject(t *testing.T, repo, testCmd, worktreesDir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "test_cmd = \"" + testCmd + "\"\nworktrees_dir = " + testenv.Quote(worktreesDir) + "\n"
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestRunScopeFlagValidatedBeforeRepo: a bad --scope fails while parsing the
// flags, before the repository is looked up or anything is recorded, so these
// run without a repository.
func TestRunScopeFlagValidatedBeforeRepo(t *testing.T) {
	for _, tc := range []struct {
		scope, want string
	}{
		{"/abs/path", "absolute"},
		{"frontend/,../x", "contains .."},
		{"a,,b", "empty path"},
		{"a/../../b", "contains .."},
	} {
		err := cmdRun(context.Background(), []string{"add a page", "--scope", tc.scope})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("--scope %q: error = %v, want one containing %q", tc.scope, err, tc.want)
		}
	}
}

// TestRunScopeFlagBeforeTheTask: the flag may come before the task as well as
// after it, as the other run flags may.
func TestRunScopeFlagBeforeTheTask(t *testing.T) {
	err := cmdRun(context.Background(), []string{"--scope", "/abs", "add a page"})
	if err == nil || !strings.Contains(err.Error(), "absolute") {
		t.Fatalf("error = %v, want the absolute scope refused", err)
	}
}

// TestCleanArgParsing: clean takes an optional task ID and nothing else; the
// errors surface before the repository is looked up.
func TestCleanArgParsing(t *testing.T) {
	if err := cmdClean(context.Background(), []string{"T-1", "T-2"}); err == nil ||
		!strings.Contains(err.Error(), "usage: anjir2 clean") {
		t.Errorf("two IDs: error = %v, want the usage line", err)
	}
	// One argument passes parsing and fails on the repository lookup instead.
	// The lookup must find no repository, so run outside any checkout.
	t.Chdir(t.TempDir())
	if err := cmdClean(context.Background(), []string{"T-1"}); err == nil ||
		strings.Contains(err.Error(), "usage") {
		t.Errorf("one ID: error = %v, want a repository error, not the usage", err)
	}
}

// TestReportArgParsing tests the report command with fixed positional grammar.
// No flag scanning: text starting with '-' or '--' is literal.
func TestReportArgParsing(t *testing.T) {
	for _, tc := range []struct {
		name        string
		args        []string
		stdin       string // input to stdin when text is "-"
		wantTaskID  string
		wantRole    string
		wantText    string // expected stored report text (trimmed)
		wantErr     string // substring expected in error, or "" for no error
		wantErrRole string // for invalid role errors, check for valid choices
	}{
		// Literal text cases: these should NOT be treated as flags
		{"literal -done", []string{"T-1", "-done"}, "", "T-1", "", "-done", "", ""},
		{"literal --heading", []string{"T-1", "--heading"}, "", "T-1", "", "--heading", "", ""},
		{"literal --role two args", []string{"T-1", "--role"}, "", "T-1", "", "--role", "", ""},
		{"literal - done: x", []string{"T-1", "- done: x"}, "", "T-1", "", "- done: x", "", ""},

		// Role with stdin
		{"role reviewer stdin", []string{"T-1", "--role", "reviewer", "-"}, "stdin content", "T-1", "reviewer", "stdin content", "", ""},

		// Role with literal text
		{"role reviewer text", []string{"T-1", "--role", "reviewer", "looks good"}, "", "T-1", "reviewer", "looks good", "", ""},

		// Invalid role - must mention valid choices
		{"role foo", []string{"T-1", "--role", "foo", "x"}, "", "", "", "", "unknown role", "reviewer"},

		// Usage errors: wrong argument count
		{"no args", []string{}, "", "", "", "", "usage", ""},
		{"one arg", []string{"T-1"}, "", "", "", "", "usage", ""},
		{"three args", []string{"T-1", "a", "b"}, "", "", "", "", "usage", ""},
		{"five args", []string{"T-1", "--role", "reviewer", "x", "extra"}, "", "", "", "", "usage", ""},

		// Empty task ID
		{"empty task", []string{"", "text"}, "", "", "", "", "usage", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initRepo(t)
			writeProject(t, repo, "true", t.TempDir())
			// Create the task using the ledger
			if tc.wantTaskID != "" {
				l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
				if err != nil {
					t.Fatalf("open ledger: %v", err)
				}
				defer l.Close()
				if _, err := l.NewTask(tc.wantTaskID, "one-shot", "main"); err != nil {
					t.Fatalf("create task: %v", err)
				}
			}

			// Change to the repo directory so repoRoot() works
			oldWd, _ := os.Getwd()
			if err := os.Chdir(repo); err != nil {
				t.Fatalf("chdir: %v", err)
			}
			defer func() { _ = os.Chdir(oldWd) }()

			// Set up stdin if needed
			oldStdin := os.Stdin
			if tc.stdin != "" {
				r, w, err := os.Pipe()
				if err != nil {
					t.Fatalf("pipe: %v", err)
				}
				if _, err := w.WriteString(tc.stdin); err != nil {
					t.Fatalf("write stdin: %v", err)
				}
				w.Close()
				os.Stdin = r
				defer func() { os.Stdin = oldStdin }()
			}

			err := cmdReport(context.Background(), tc.args)
			if tc.wantErr == "" {
				if err != nil {
					t.Errorf("error = %v, want none", err)
					return
				}
				// Assert the report was stored correctly
				inbox := filepath.Join(repo, ".anjir2", "inbox")
				entries, readErr := os.ReadDir(filepath.Join(inbox, tc.wantTaskID))
				if readErr != nil {
					t.Fatalf("read inbox: %v", readErr)
				}
				if len(entries) != 1 {
					t.Fatalf("inbox has %d entries, want 1", len(entries))
				}
				// Check role in filename
				name := entries[0].Name()
				if tc.wantRole == "" {
					if strings.Contains(name, ".reviewer.") {
						t.Errorf("filename %q has role tag, want none", name)
					}
				} else {
					if !strings.Contains(name, "."+tc.wantRole+".") {
						t.Errorf("filename %q missing role tag .%s.", name, tc.wantRole)
					}
				}
				// Check content - read from the task folder
				content, readErr := os.ReadFile(filepath.Join(inbox, tc.wantTaskID, name))
				if readErr != nil {
					t.Fatalf("read report: %v", readErr)
				}
				if got := strings.TrimSpace(string(content)); got != tc.wantText {
					t.Errorf("report text = %q, want %q", got, tc.wantText)
				}
			} else {
				if err == nil {
					t.Errorf("error = nil, want one containing %q", tc.wantErr)
				} else if !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("error = %v, want one containing %q", err, tc.wantErr)
				}
				if tc.wantErrRole != "" && !strings.Contains(err.Error(), tc.wantErrRole) {
					t.Errorf("error = %v, want one containing valid role %q", err, tc.wantErrRole)
				}
			}
		})
	}
}

// TestRunHoldReachesRequest: --hold reaches app.Run's request as Hold.
func TestRunHoldReachesRequest(t *testing.T) {
	f := withRunApp(t)
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	t.Chdir(repo)
	if err := cmdRun(context.Background(), []string{"build it", "--hold"}); err != nil {
		t.Fatalf("cmdRun --hold: %v", err)
	}
	if !f.req.Hold {
		t.Fatal("request Hold = false with --hold, want true")
	}
	if err := cmdRun(context.Background(), []string{"build it"}); err != nil {
		t.Fatalf("cmdRun: %v", err)
	}
	if f.req.Hold {
		t.Fatal("request Hold = true without --hold, want false")
	}
}

// TestRunHoldFlagRefusals: --hold refusals never mask an earlier error.
func TestRunHoldFlagRefusals(t *testing.T) {
	f := withRunApp(t)
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	t.Chdir(repo)
	if err := cmdRun(context.Background(), []string{"work", "--hold"}); err != nil || !f.req.Hold || f.req.Prompt != "work" {
		t.Fatalf("valid --hold: err %v, request %+v", err, f.req)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"work", "--hold", "--merge", "main"}, holdWithMerge},
		{[]string{"work", "--hold", "--brief-only"}, holdWithBriefOnly},
		{[]string{"work", "--hold", "--brief-only", "--brief-fixed", "T-1"}, briefOnlyWithFixed},
		{[]string{"work", "--hold", "--merge", "main", "--brief-only"}, mergeWithBriefOnly},
	} {
		f.req = flow.Request{}
		err := cmdRun(context.Background(), tc.args)
		if err == nil || err.Error() != tc.want || f.req.Prompt != "" || f.req.Hold {
			t.Fatalf("cmdRun(%q) = %v, request %+v; want exactly %q and no App call", tc.args, err, f.req, tc.want)
		}
	}
}
