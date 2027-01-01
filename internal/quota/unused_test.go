package quota

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

func unusedFetcher(lane string) Fetcher {
	return func(_ context.Context, c Credential) ([]Line, error) {
		return []Line{{
			Lane: lane, Account: c.Account, Window: "5h",
			UsedPct: 20, HasUsedPct: true,
			Resets: testNow.Add(time.Hour), ReadAt: testNow, Source: "api",
		}}, nil
	}
}

func unusedBuiltin(home string, s Settings) *Builtin {
	b := &Builtin{
		Settings: s,
		Sources:  DefaultSources(home),
		Fetchers: map[string]Fetcher{
			"anthropic": unusedFetcher("claude"),
			"openai":    unusedFetcher("openai"),
			"kenari":    unusedFetcher("kenari"),
			"zai":       unusedFetcher("zai"),
		},
		Getenv: fakeGetenv,
		Now:    func() time.Time { return testNow },
	}
	return b
}

func unusedDefaultHome(home string) []string {
	return []string{filepath.Join(home, ".claude")}
}

func TestUnusedAccounts(t *testing.T) {
	ctx := context.Background()

	t.Run("unused row", func(t *testing.T) {
		home := t.TempDir()
		s := Settings{Credentials: map[string]map[string]CredentialSource{
			"zai": {"pi": tokenSource(t, home, "zai-pi", "zai-token")},
		}}
		b := unusedBuiltin(home, s)
		got := b.Unused(ctx, nil, unusedDefaultHome(home))
		want := []string{
			`unused: zai pi: add { harness = "pi", model = "zai/<model>" } to .anjir2/project.toml`,
		}
		if !slices.Equal(got, want) {
			t.Fatalf("Unused = %q, want %q", got, want)
		}
	})

	t.Run("used account", func(t *testing.T) {
		home := t.TempDir()
		s := Settings{Credentials: map[string]map[string]CredentialSource{
			"zai": {"pi": tokenSource(t, home, "zai-pi", "zai-token")},
		}}
		b := unusedBuiltin(home, s)
		lanes := []UnusedLane{{Harness: "pi", Model: "zai/glm-5.3"}}
		if got := b.Unused(ctx, lanes, unusedDefaultHome(home)); len(got) != 0 {
			t.Fatalf("Unused = %q, want none", got)
		}
	})

	t.Run("second config dir no lane reads", func(t *testing.T) {
		home := t.TempDir()
		def := filepath.Join(home, ".claude")
		other := filepath.Join(home, ".claude-b")
		s := Settings{Credentials: map[string]map[string]CredentialSource{
			"anthropic": {"claude": {ConfigDirs: []string{def, other}}},
		}}
		b := unusedBuiltin(home, s)
		got := b.Unused(ctx, nil, unusedDefaultHome(home))
		want := []string{`unused: claude claude:b: set seat.<seat>.claude-home to ` + other + ` for a seat that runs claude`}
		if !slices.Equal(got, want) {
			t.Fatalf("Unused = %q, want %q", got, want)
		}
	})

	t.Run("second config dir reached through a Claude home", func(t *testing.T) {
		home := t.TempDir()
		def := filepath.Join(home, ".claude")
		other := filepath.Join(home, ".claude-b")
		s := Settings{Credentials: map[string]map[string]CredentialSource{
			"anthropic": {"claude": {ConfigDirs: []string{def, other}}},
		}}
		b := unusedBuiltin(home, s)
		if got := b.Unused(ctx, nil, []string{def, other}); len(got) != 0 {
			t.Fatalf("Unused = %q, want none", got)
		}
	})

	t.Run("borrowed login", func(t *testing.T) {
		home := t.TempDir()
		writeCodexAuth(t, home, codexAuthDoc)
		b := unusedBuiltin(home, Settings{})
		lanes := []UnusedLane{{Harness: "pi", Model: "openai/gpt-6.1-sol"}}
		got := b.Unused(ctx, lanes, unusedDefaultHome(home))
		if len(got) != 0 {
			t.Fatalf("Unused = %q, want none: pi read the codex login", got)
		}
	})

	t.Run("named account shares harness token", func(t *testing.T) {
		home := t.TempDir()
		s := Settings{
			Credentials: map[string]map[string]CredentialSource{
				"openai": {"codex": tokenSource(t, home, "codex", "shared-token")},
			},
			Accounts: map[string]map[string]CredentialSource{
				"openai": {"A": tokenSource(t, home, "a", "shared-token")},
			},
		}
		b := unusedBuiltin(home, s)
		lanes := []UnusedLane{{Harness: "codex", Model: "gpt-5"}}
		if got := b.Unused(ctx, lanes, unusedDefaultHome(home)); len(got) != 0 {
			t.Fatalf("Unused = %q, want none: the named account shares the codex login", got)
		}
	})

	t.Run("named anthropic account with config dir", func(t *testing.T) {
		home := t.TempDir()
		dir := filepath.Join(home, "work-profile")
		s := Settings{
			Credentials: map[string]map[string]CredentialSource{
				"anthropic": {"claude": {ConfigDirs: []string{filepath.Join(home, ".claude")}}},
			},
			Accounts: map[string]map[string]CredentialSource{
				"anthropic": {"W": {ConfigDirs: []string{dir}}},
			},
		}
		b := unusedBuiltin(home, s)
		got := b.Unused(ctx, nil, unusedDefaultHome(home))
		want := []string{`unused: claude W: set seat.<seat>.claude-home to ` + dir + ` for a seat that runs claude`}
		if !slices.Equal(got, want) {
			t.Fatalf("Unused = %q, want %q", got, want)
		}
	})

	t.Run("unreadable and ended accounts not listed", func(t *testing.T) {
		home := t.TempDir()
		s := Settings{
			Credentials: map[string]map[string]CredentialSource{
				"kenari": {"pi": tokenSource(t, home, "kenari-pi", "kenari-token")},
				"zai":    {"pi": {File: filepath.Join(home, "missing.json"), Token: "access"}},
			},
			inactive: []inactiveEntry{{Provider: "openai"}},
		}
		b := unusedBuiltin(home, s)
		b.Fetchers["openai"] = func(context.Context, Credential) ([]Line, error) {
			return nil, errors.New("down")
		}
		got := b.Unused(ctx, nil, unusedDefaultHome(home))
		want := []string{
			`unused: kenari pi: add { harness = "pi", model = "kenari/<model>" } to .anjir2/project.toml`,
		}
		if !slices.Equal(got, want) {
			t.Fatalf("Unused = %q, want %q", got, want)
		}
	})

	t.Run("command provider", func(t *testing.T) {
		home := t.TempDir()
		providers := map[string]provtable.Provider{"acme": {Name: "acme", Lane: "acme", Cmd: "true"}}
		s := Settings{Providers: providers}
		b := &Builtin{
			Settings:  s,
			Sources:   DefaultSources(home),
			Providers: providers,
			Fetchers: map[string]Fetcher{
				"acme": func(_ context.Context, c Credential) ([]Line, error) {
					return []Line{{
						Lane: "acme", Account: c.Account, Window: "5h",
						UsedPct: 10, HasUsedPct: true,
						Resets: testNow.Add(time.Hour), ReadAt: testNow, Source: "api",
					}}, nil
				},
			},
			Now: func() time.Time { return testNow },
		}
		got := b.Unused(ctx, nil, unusedDefaultHome(home))
		want := []string{
			`unused: acme cmd: add { harness = "<harness>", model = "acme/<model>" } to .anjir2/project.toml`,
		}
		if !slices.Equal(got, want) {
			t.Fatalf("Unused = %q, want %q", got, want)
		}
		lanes := []UnusedLane{{Harness: "acme", Model: "acme/plan"}}
		if got := b.Unused(ctx, lanes, unusedDefaultHome(home)); len(got) != 0 {
			t.Fatalf("Unused with a counted lane = %q, want none", got)
		}
	})

	t.Run("doubt with a provider", func(t *testing.T) {
		home := t.TempDir()
		s := Settings{Credentials: map[string]map[string]CredentialSource{
			"zai": {"pi": tokenSource(t, home, "zai-pi", "zai-token")},
		}}
		b := unusedBuiltin(home, s)
		lanes := []UnusedLane{{Harness: "opencode", Model: "zai/glm-5.3"}}
		got := b.Unused(ctx, lanes, unusedDefaultHome(home))
		want := []string{
			`unused: zai pi: add { harness = "pi", model = "zai/<model>" } to .anjir2/project.toml; may be in use: the login of opencode/zai/glm-5.3 cannot be read`,
		}
		if !slices.Equal(got, want) {
			t.Fatalf("Unused = %q, want %q", got, want)
		}
	})

	t.Run("doubt with no provider", func(t *testing.T) {
		home := t.TempDir()
		s := Settings{Credentials: map[string]map[string]CredentialSource{
			"zai": {"pi": tokenSource(t, home, "zai-pi", "zai-token")},
		}}
		b := unusedBuiltin(home, s)
		lanes := []UnusedLane{{Harness: "pi", Model: "m1"}}
		got := b.Unused(ctx, lanes, unusedDefaultHome(home))
		want := []string{
			`unused: zai pi: add { harness = "pi", model = "zai/<model>" } to .anjir2/project.toml; may be in use: the login of pi/m1 cannot be read`,
		}
		if !slices.Equal(got, want) {
			t.Fatalf("Unused = %q, want %q", got, want)
		}
	})

	t.Run("doubt from expired login", func(t *testing.T) {
		home := t.TempDir()
		expired := tokenSource(t, home, "expired", "old-token")
		expired.Expires = "exp"
		writeFixture(t, expired.File, `{"access":"old-token","exp":"2020-01-01T00:00:00Z"}`)
		s := Settings{Credentials: map[string]map[string]CredentialSource{
			"zai": {
				"pi":       tokenSource(t, home, "zai-pi", "zai-token"),
				"opencode": expired,
			},
		}}
		b := unusedBuiltin(home, s)
		lanes := []UnusedLane{{Harness: "opencode", Model: "zai/glm-5.3"}}
		got := b.Unused(ctx, lanes, unusedDefaultHome(home))
		want := []string{
			`unused: zai pi: add { harness = "pi", model = "zai/<model>" } to .anjir2/project.toml; may be in use: the login of opencode/zai/glm-5.3 cannot be read`,
		}
		if !slices.Equal(got, want) {
			t.Fatalf("Unused = %q, want %q", got, want)
		}
	})
}
