package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/usage"
)

var locT0 = time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)

// locSession puts one claude session file for worktree dir under claudeHome.
func locSession(t *testing.T, claudeHome, dir string, mtime time.Time) {
	t.Helper()
	slug := strings.NewReplacer("/", "-", ".", "-").Replace(dir)
	folder := filepath.Join(claudeHome, "projects", slug)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"timestamp":"` + locT0.Format(time.RFC3339Nano) + `","message":{"id":"m1","model":"claude-sonnet-5-5","usage":{"input_tokens":11,"output_tokens":2}}}` + "\n"
	path := filepath.Join(folder, "s.jsonl")
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

// locEnv returns a ledger in a temp dir, a worktrees dir and the task worktree, with HOME and
// CLAUDE_CONFIG_DIR pointed at empty temp dirs.
func locEnv(t *testing.T) (l *ledger.Ledger, worktrees, wt, home, env string) {
	t.Helper()
	home, env = t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", env)
	worktrees = filepath.Join(t.TempDir(), "wt")
	wt = filepath.Join(worktrees, "T-204")
	return boardTestLedger(t), worktrees, wt, home, env
}

func locDeps(t *testing.T, l *ledger.Ledger) func(string, string) (time.Time, error) {
	t.Helper()
	repo := t.TempDir()
	a := New(Opts{HarnessOverrides: filepath.Join(t.TempDir(), "none.toml")})
	d, err := a.flowDeps(l, repo, config.Project{}, nil)
	if err != nil {
		t.Fatalf("flowDeps: %v", err)
	}
	return d.Activity
}

func locTokens(l *ledger.Ledger, worktrees string) []string {
	run := ledger.Run{Role: "code-writer", Harness: "claude", Model: "claude-sonnet-5-5", StartedAt: locT0.Add(-time.Hour).Format(time.RFC3339Nano)}
	out := runTokens(usageLocator(l, config.Project{}), harnessKind(nil), filepath.Join(worktrees, "T-204"), ledger.Task{ID: "T-204"}, []ledger.Run{run}, locT0.Add(time.Hour))
	return []string{out[0].Err, strconv.FormatInt(out[0].Input, 10)}
}

func TestFlowDepsActivityUsesWriterHomeSetting(t *testing.T) {
	l, _, wt, _, env := locEnv(t)
	setting := t.TempDir()
	want := locT0.Add(time.Minute)
	locSession(t, setting, wt, want)
	locSession(t, env, wt, locT0.Add(time.Hour)) // must lose to the setting
	if err := l.SetSetting(lanekeys.WriterClaudeHomeKey(config.Project{}), setting); err != nil {
		t.Fatal(err)
	}
	got, err := locDeps(t, l)("claude", wt)
	if err != nil || !got.Equal(want) {
		t.Fatalf("Activity = %v, %v; want %v from the setting's home", got, err, want)
	}
}

func TestRunTokensUsesWriterHomeSetting(t *testing.T) {
	l, worktrees, wt, _, env := locEnv(t)
	setting := t.TempDir()
	locSession(t, setting, wt, locT0)
	if err := l.SetSetting(lanekeys.WriterClaudeHomeKey(config.Project{}), setting); err != nil {
		t.Fatal(err)
	}
	if got := locTokens(l, worktrees); got[0] != "" || got[1] != "11" {
		t.Fatalf("runTokens = %v; want no error and 11 input", got)
	}
	_ = env
}

func TestUsageLocatorUnsetOrEmptyFallsBackToSearch(t *testing.T) {
	for _, empty := range []bool{false, true} {
		l, worktrees, wt, home, _ := locEnv(t)
		if empty {
			if err := l.SetSetting(lanekeys.WriterClaudeHomeKey(config.Project{}), ""); err != nil {
				t.Fatal(err)
			}
		}
		if (usageLocator(l, config.Project{}) != usage.Locator{}) {
			t.Fatalf("usageLocator = %+v, want the zero value", usageLocator(l, config.Project{}))
		}
		want := locT0.Add(time.Minute)
		locSession(t, filepath.Join(home, ".claude-x"), wt, want)
		got, err := locDeps(t, l)("claude", wt)
		if err != nil || !got.Equal(want) {
			t.Fatalf("empty=%v: Activity = %v, %v; want %v", empty, got, err, want)
		}
		if tok := locTokens(l, worktrees); tok[0] != "" || tok[1] != "11" {
			t.Fatalf("empty=%v: runTokens = %v", empty, tok)
		}
	}
}

func TestUsageLocatorFailingSettingReadFallsBack(t *testing.T) {
	l, worktrees, wt, home, _ := locEnv(t)
	want := locT0.Add(time.Minute)
	locSession(t, filepath.Join(home, ".claude-x"), wt, want)
	if err := l.Close(); err != nil { // every later read fails
		t.Fatal(err)
	}
	if _, _, err := l.Setting(lanekeys.WriterClaudeHomeKey(config.Project{})); err == nil {
		t.Fatal("setting read on a closed ledger should fail")
	}
	if (usageLocator(l, config.Project{}) != usage.Locator{}) {
		t.Fatalf("usageLocator = %+v, want the zero value", usageLocator(l, config.Project{}))
	}
	got, err := locDeps(t, l)("claude", wt)
	if err != nil || !got.Equal(want) {
		t.Fatalf("Activity = %v, %v; want %v", got, err, want)
	}
	if tok := locTokens(l, worktrees); tok[0] != "" {
		t.Fatalf("runTokens error = %q", tok[0])
	}
}
