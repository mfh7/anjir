package refresher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestWindowWarnedKey(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	seen := map[string]string{}
	for _, m := range []string{"claude-x", "gpt-4.1", "", "a b", "a/b", "hex-6161", "hex-", "é"} {
		k := windowWarnedKey(m)
		if strings.ContainsAny(strings.TrimPrefix(k, windowWarnedPrefix), " /\x00") {
			t.Errorf("key %q of %q holds an unsafe character", k, m)
		}
		if other, dup := seen[k]; dup {
			t.Errorf("models %q and %q share key %q", m, other, k)
		}
		seen[k] = m
	}
	if got := windowWarnedKey("claude-x"); got != "window.warned.claude-x" {
		t.Errorf("plain id key = %q", got)
	}
}

// TestUnknownWindowWarningIsRemembered: the ledger holds the warning, so a
// second refresher over the same ledger (a watchdog restart) stays silent for
// the same model and warns for another.
func TestUnknownWindowWarningIsRemembered(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	g := newRefreshRig(t)
	if err := g.r.warnUnknownWindow("manager", "claude-mystery"); err == nil || !strings.Contains(err.Error(), `[models."claude-mystery"]`) || !strings.Contains(err.Error(), "refresh.manager.window <tokens>") {
		t.Fatalf("first warning = %v", err)
	}
	if v := g.l.settings[windowWarnedKey("claude-mystery")]; v == "" {
		t.Fatal("the warning was not remembered in the ledger")
	}
	restarted := New(g.l, g.p, g.clock, g.measure, g.lastPrompt, g.hook, "/default", testSeats)
	if err := restarted.warnUnknownWindow("manager", "claude-mystery"); err != nil {
		t.Fatalf("same model after restart warned again: %v", err)
	}
	if err := restarted.warnUnknownWindow("architect", "other-model"); err == nil || !strings.Contains(err.Error(), "other-model") {
		t.Fatalf("a different model gave %v, want its own warning", err)
	}
}

// TestRefreshSeatWithProjectModelWindow: a model that is in no table is
// refreshed once the project gives it a window.
func TestRefreshSeatWithProjectModelWindow(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	g := newRefreshRig(t)
	home := t.TempDir()
	g.set(claudeHomeKey, home)
	path, err := ctxmeter.TranscriptPath(home, testRepoDir, "sess-m")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	rec := `{"type":"assistant","message":{"model":"gpt-x","usage":{"input_tokens":50000}}}` + "\n"
	if err := os.WriteFile(path, []byte(rec), 0o600); err != nil {
		t.Fatal(err)
	}
	project := map[string]int{"gpt-x": 100000}
	g.r = New(g.l, g.p, g.clock, func(p string, w int) (ctxmeter.Result, error) {
		return ctxmeter.MeasureWith(p, w, project)
	}, g.lastPrompt, g.hook, "/default", testSeats)
	g.must(g.tick())
	g.after(refreshIdleFor + time.Second)
	g.must(g.tick())
	g.grace()
	g.requireSent("m1", wrapText("manager", 50, 100000, `[models."gpt-x"] window in project.toml`))
}
