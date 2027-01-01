package quota

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/quota/internal/claude"
)

var _ HomeReader = (*Builtin)(nil)

// homeBuiltin returns the built-in reader of home with the fake server's
// anthropic fetcher and the fake Keychain of fetchers_test.go: the default
// profile is <home>/.claude, as DefaultFetchers has it.
func homeBuiltin(t *testing.T, home string, s Settings) (*Builtin, *quotaServer, *claudeKeychain) {
	t.Helper()
	srv := newQuotaServer(t, claudeBody)
	kc := newClaudeKeychain()
	b := NewBuiltin(home, s)
	b.Now = func() time.Time { return testNow }
	b.Fetchers["anthropic"] = AnthropicFetcher(srv.srv.Client(), srv.srv.URL, filepath.Join(home, ".claude"), kc.read)
	return b, srv, kc
}

// errorText is an error's text, "" for nil, so two errors compare by text.
func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// TestBuiltinReadHomeConfigDir: a home that quota.toml names as a config dir is
// read with that credential and its suffixed Keychain item, and its memo entry
// is the credential's, so Machine and Read share it.
func TestBuiltinReadHomeConfigDir(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	def := filepath.Join(home, ".claude")
	other := filepath.Join(home, ".claude-b")
	writeClaudeLogin(t, def, "f-test", time.Now().Add(time.Hour))
	writeClaudeLogin(t, other, "b-test", time.Now().Add(time.Hour))
	s := Settings{Credentials: map[string]map[string]CredentialSource{
		"anthropic": {"claude": {ConfigDirs: []string{def, other}}},
	}}
	b, srv, kc := homeBuiltin(t, home, s)

	// The home may come with a trailing slash: the match is by clean path.
	r, checked, err := b.ReadHome(ctx, config.Lane{Harness: "claude", Model: "sonnet"}, other+"/")
	if err != nil || !checked || r.Percent != 65 {
		t.Fatalf("ReadHome = %+v checked %v err %v, want 65 percent", r, checked, err)
	}
	if got := srv.tokens(); len(got) != 1 || got[0] != "Bearer b-test" {
		t.Fatalf("server saw %v, want one call with the other profile's login", got)
	}
	if asked := kc.services(); len(asked) != 1 || asked[0] != claude.Service(other, false) {
		t.Fatalf("keychain asked for %v, want the suffixed item of %s", asked, other)
	}

	// Machine reads the default profile once; the other one is its memo entry.
	b.Machine(ctx)
	if got := srv.tokens(); len(got) != 2 || got[1] != "Bearer f-test" {
		t.Fatalf("server saw %v, want one more call with the default profile's login", got)
	}
	// Read of the lane reads creds[0], the default profile, which Machine
	// already fetched: no call.
	if _, _, err := b.Read(ctx, config.Lane{Harness: "claude", Model: "sonnet"}); err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got := srv.tokens(); len(got) != 2 {
		t.Fatalf("server saw %v, want no call from the memo", got)
	}
}

// TestBuiltinReadHomeOwnDir: a home that no credential names is read as itself,
// under a memo entry of its own, while the default home stays the built-in
// credential that shares its entry with Read.
func TestBuiltinReadHomeOwnDir(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	def := filepath.Join(home, ".claude")
	writer := filepath.Join(home, "profiles", "w")
	writeClaudeLogin(t, def, "f-test", time.Now().Add(time.Hour))
	writeClaudeLogin(t, writer, "w-test", time.Now().Add(time.Hour))
	b, srv, kc := homeBuiltin(t, home, Settings{})

	r, checked, err := b.ReadHome(ctx, config.Lane{Harness: "claude", Model: "opus"}, writer)
	if err != nil || !checked || r.Percent != 65 {
		t.Fatalf("ReadHome = %+v checked %v err %v, want 65 percent", r, checked, err)
	}
	// The default home is the built-in claude:a credential, so ReadHome and
	// Read of it share one fetch.
	if _, _, err := b.ReadHome(ctx, config.Lane{Harness: "claude", Model: "opus"}, def); err != nil {
		t.Fatalf("ReadHome of the default home: %v", err)
	}
	if _, _, err := b.Read(ctx, config.Lane{Harness: "claude", Model: "sonnet"}); err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got := srv.tokens(); len(got) != 2 || got[0] != "Bearer w-test" || got[1] != "Bearer f-test" {
		t.Fatalf("server saw %v, want the writer's login once and the default's once", got)
	}
	want := []string{claude.Service(writer, false), "Claude Code-credentials"}
	if asked := kc.services(); len(asked) != 2 || asked[0] != want[0] || asked[1] != want[1] {
		t.Fatalf("keychain asked for %v, want %v", asked, want)
	}
}

// TestBuiltinReadHomeNoProfile: a home that is not a directory is ErrNoKey with
// the path in the text, and no other profile is read in its place.
func TestBuiltinReadHomeNoProfile(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	writeClaudeLogin(t, filepath.Join(home, ".claude"), "f-test", time.Now().Add(time.Hour))
	b, srv, kc := homeBuiltin(t, home, Settings{})
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, claudeHome := range []string{filepath.Join(t.TempDir(), "missing"), file} {
		_, checked, err := b.ReadHome(ctx, config.Lane{Harness: "claude", Model: "sonnet"}, claudeHome)
		if !checked || !errors.Is(err, ErrNoKey) || Reason(err) != "no-key" {
			t.Fatalf("%s: checked %v err %v, want checked and ErrNoKey", claudeHome, checked, err)
		}
		if want := "anthropic via claude: no Claude profile at " + claudeHome; errorText(err) != want {
			t.Fatalf("%s: err = %q, want %q", claudeHome, errorText(err), want)
		}
	}
	if got := srv.tokens(); len(got) != 0 {
		t.Fatalf("server saw %v, want no call", got)
	}
	if asked := kc.services(); len(asked) != 0 {
		t.Fatalf("keychain asked for %v, want nothing", asked)
	}
}

// TestBuiltinReadHomeSameAsRead: every lane ReadHome cannot bind a home to reads
// exactly as Read, the override command included.
func TestBuiltinReadHomeSameAsRead(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	writer := filepath.Join(home, "profiles", "w")
	writeClaudeLogin(t, filepath.Join(home, ".claude"), "f-test", time.Now().Add(time.Hour))
	writeClaudeLogin(t, writer, "w-test", time.Now().Add(time.Hour))
	b, srv, _ := homeBuiltin(t, home, Settings{})

	for _, tc := range []struct {
		lane       config.Lane
		claudeHome string
	}{
		{config.Lane{Harness: "claude", Model: "sonnet"}, ""},
		{config.Lane{Harness: "claude", Model: "deepseek/x"}, writer},
		{config.Lane{Harness: "pi", Model: "anthropic/x"}, writer},
		{config.Lane{Harness: "codex", Model: "gpt-5"}, writer},
	} {
		want, wantChecked, wantErr := b.Read(ctx, tc.lane)
		got, checked, err := b.ReadHome(ctx, tc.lane, tc.claudeHome)
		if got != want || checked != wantChecked || errorText(err) != errorText(wantErr) {
			t.Fatalf("%v with home %q = %+v checked %v err %v, want Read's %+v checked %v err %v",
				tc.lane, tc.claudeHome, got, checked, errorText(err), want, wantChecked, errorText(wantErr))
		}
	}
	if got := srv.tokens(); len(got) != 1 || got[0] != "Bearer f-test" {
		t.Fatalf("server saw %v, want one call with the default profile's login", got)
	}

	// The override command wins for a lane with a home too.
	runs := 0
	b2, srv2, _ := homeBuiltin(t, home, Settings{Cmd: "check"})
	b2.Run = func(context.Context, []string, []string) (string, error) {
		runs++
		return "42\n", nil
	}
	r, checked, err := b2.ReadHome(ctx, config.Lane{Harness: "claude", Model: "sonnet"}, writer)
	if err != nil || !checked || r.Percent != 42 || runs != 1 {
		t.Fatalf("override: %+v checked %v err %v runs %d, want 42 from one run", r, checked, err, runs)
	}
	if got := srv2.tokens(); len(got) != 0 {
		t.Fatalf("server saw %v, want no call", got)
	}
}

// TestBuiltinReadHomeCmdProvider: a command provider of anthropic is read as
// Read reads it, never with the home's login: ReadHome, Read and Machine share
// one run, and the claude lines carry account cmd.
func TestBuiltinReadHomeCmdProvider(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot start a shell script by name")
	}
	ctx := context.Background()
	home := t.TempDir()
	writer := filepath.Join(home, "profiles", "w")
	count := filepath.Join(home, "count")
	writeQuotaFile(t, home, fmt.Sprintf("[provider.anthropic]\nlane = \"claude\"\ncmd = %q\n", countingScript(t, home, count)))
	b := NewBuiltin(home, loadSettingsFor(t, home))
	lane := config.Lane{Harness: "claude", Model: "sonnet"}

	got, checked, err := b.ReadHome(ctx, lane, writer)
	want, wantChecked, wantErr := b.Read(ctx, lane)
	if err != nil || !checked || got.Percent != 75 || got != want || checked != wantChecked || errorText(err) != errorText(wantErr) {
		t.Fatalf("ReadHome = %+v checked %v err %v, want 75 left as Read's %+v %v %v", got, checked, err, want, wantChecked, wantErr)
	}
	var claude []string
	for _, l := range b.Machine(ctx) {
		if l.Lane == "claude" {
			claude = append(claude, fmt.Sprintf("%s %s %s", l.Account, l.Window, l.Source))
		}
	}
	if w := []string{"cmd anthropic-claude cmd"}; !slices.Equal(claude, w) {
		t.Errorf("claude lines = %q, want %q", claude, w)
	}
	if data, err := os.ReadFile(count); err != nil || strings.Count(string(data), "x") != 1 {
		t.Errorf("command runs = %q (%v), want one for ReadHome, Read and Machine", data, err)
	}
}
