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
	"github.com/mfh7/anjir/v2/internal/testenv"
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
	testenv.Home(t, home)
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

// piLocSession writes one pi session file for wt under a fresh home: the
// session header starts at start and the newest message record is rec.
func piLocSession(t *testing.T, home, wt string, start time.Time, rec string) {
	t.Helper()
	slug := "--" + strings.ReplaceAll(strings.TrimPrefix(wt, "/"), "/", "-") + "--"
	dir := filepath.Join(home, ".pi", "agent", "sessions", slug)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	head := `{"type":"session","timestamp":"` + start.Format(time.RFC3339Nano) + `"}`
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(head+"\n"+rec+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// claudeLocSession writes one claude session file for wt under claudeHome with
// the given records; claude files are dated by their first timestamped record.
func claudeLocSession(t *testing.T, claudeHome, wt string, recs ...string) {
	t.Helper()
	slug := strings.NewReplacer("/", "-", ".", "-").Replace(wt)
	dir := filepath.Join(claudeHome, "projects", slug)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(strings.Join(recs, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestApiErrorBlockedSourceGatesRuns (GitHub #60): the watchdog source answers
// with the label of the newest NON-transient provider error of the run seat's
// own session: the reporter's pi usage-limit line, and a Claude error in the
// seat profile home (seat.brief-reviewer.claude-home) even while the fallback
// home holds a clean session for the same worktree, because
// findClaudeSessionDir stops at the first home that has the folder. The home
// the flow recorded beside the run (run-claude-home:<id>, WATCHHOME) wins
// over the seat profile, and a run without a record (runID 0: a run launched
// before the change, a hand run) keeps the seat and writer fallbacks. It
// answers false for a transient error, a session older than the run, an
// unsupported harness, and a seat with no error in the home it resolves to,
// so a failed or inapplicable read never marks a run.
func TestApiErrorBlockedSourceGatesRuns(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "unused-claude-dir"))
	l := boardTestLedger(t)
	if err := l.SetSetting("seat.brief-reviewer.claude-home", filepath.Join(home, "prof-b")); err != nil {
		t.Fatal(err)
	}
	src := apiErrorBlockedSource(l, config.Project{}, harnessKind(nil))
	since := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)
	usageLimit := `{"type":"message","timestamp":"2026-12-18T09:30:00.000Z","message":{"role":"assistant","stopReason":"error","errorMessage":"The ChatGPT user has reached their Subscription Sharing usage limit"}}`
	overloaded := `{"type":"message","timestamp":"2026-12-18T09:30:00.000Z","message":{"role":"assistant","stopReason":"error","errorMessage":"503: {\"code\":\"all_providers_failed\",\"message\":\"Our servers are currently overloaded. Please try again later.\"}"}}`

	wt := "/wt/T-60"
	piLocSession(t, home, wt, since.Add(time.Hour), usageLimit)
	label, blocked := src("pi", "code-writer", wt, since, 0)
	if !blocked {
		t.Fatalf("blocked = false, label = %q: the pi usage-limit line must gate the nudge", label)
	}
	if !strings.Contains(label, "usage limit") {
		t.Fatalf("label = %q, want the error line quoted", label)
	}

	wtTransient := "/wt/T-60t"
	piLocSession(t, home, wtTransient, since.Add(time.Hour), overloaded)
	if _, blocked := src("pi", "code-writer", wtTransient, since, 0); blocked {
		t.Fatal("a transient 503 overload must stay unmarked: its nudge paths are unchanged")
	}

	wtOld := "/wt/T-60o"
	piLocSession(t, home, wtOld, since.Add(-time.Hour), usageLimit)
	if _, blocked := src("pi", "code-writer", wtOld, since, 0); blocked {
		t.Fatal("a session that started before the run must not mark the run")
	}

	if _, blocked := src("codex", "code-writer", wt, since, 0); blocked {
		t.Fatal("an unsupported harness must answer false, not fail the tick")
	}

	wtSeat := "/wt/T-60s"
	claudeLimit := `{"type":"assistant","isApiErrorMessage":true,"apiError":"usage_limit_reached","apiErrorStatus":429,"timestamp":"2026-12-18T09:30:00.000Z","uuid":"u-60","message":{"content":[{"type":"text","text":"API Error: 429 usage limit"}]}}`
	claudeNormal := `{"type":"assistant","timestamp":"2026-12-18T09:31:00.000Z","uuid":"u-ok","message":{"id":"m-ok","model":"claude-sonnet-5-5","usage":{"input_tokens":11,"output_tokens":2}}}`
	claudeLocSession(t, filepath.Join(home, "prof-b"), wtSeat, claudeLimit)
	claudeLocSession(t, filepath.Join(home, ".claude"), wtSeat, claudeNormal)
	label, blocked = src("claude", "brief-reviewer", wtSeat, since, 0)
	if !blocked || label != "usage_limit_reached" {
		t.Fatalf("seat profile row: blocked, label = %v, %q, want true and the code", blocked, label)
	}
	if _, blocked := src("claude", "code-writer", wtSeat, since, 0); blocked {
		t.Fatal("with no seat profile the fallback home decides: its clean session must not mark the run")
	}

	wtRun := "/wt/T-60w"
	claudeLocSession(t, filepath.Join(home, "prof-c"), wtRun, claudeLimit)
	claudeLocSession(t, filepath.Join(home, "prof-b"), wtRun, claudeNormal)
	if err := l.SetSetting(ledger.RunClaudeHomeKey(11), filepath.Join(home, "prof-c")); err != nil {
		t.Fatal(err)
	}
	label, blocked = src("claude", "brief-reviewer", wtRun, since, 11)
	if !blocked || label != "usage_limit_reached" {
		t.Fatalf("recorded row: blocked, label = %v, %q, want true and the code from the recorded prof-c", blocked, label)
	}
	if _, blocked := src("claude", "brief-reviewer", wtRun, since, 0); blocked {
		t.Fatal("with no recorded home the seat profile decides: its clean session must not mark the run")
	}
}
