package quota

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

// tokenSource writes a JSON fixture holding token and returns a credential
// source that reads it. It is not an API-key source, so a harness row keeps
// its account.
func tokenSource(t *testing.T, home, name, token string) CredentialSource {
	t.Helper()
	path := writeFixture(t, filepath.Join(home, name+".json"), fmt.Sprintf(`{"access":%q}`, token))
	return CredentialSource{File: path, Token: "access"}
}

// zaiReading is one zai window of a working read, with the given plan.
func zaiReading(c Credential, plan string) []Line {
	return []Line{{
		Lane: "zai", Account: c.Account, Window: "5h",
		Used: 25, Limit: 100, HasUsed: true,
		Resets: testNow.Add(time.Hour), ReadAt: testNow, Source: "api",
		Plan: plan, Name: "Org",
	}}
}

// openAIReading is one openai window of a working read.
func openAIReading(c Credential) []Line {
	return []Line{{
		Lane: "openai", Account: c.Account, Window: "5h",
		UsedPct: 25, HasUsedPct: true,
		Resets: testNow.Add(time.Hour), ReadAt: testNow, Source: "api",
	}}
}

// machineFor reads b.Machine and returns the lines of one lane.
func machineFor(b *Builtin, lane string) []Line {
	var out []Line
	for _, l := range b.Machine(context.Background()) {
		if l.Lane == lane {
			out = append(out, l)
		}
	}
	return out
}

// acmeBuiltin is a command provider whose fetch fails with login-expired.
func acmeBuiltin(entries ...inactiveEntry) *Builtin {
	return &Builtin{
		Settings:  Settings{inactive: entries},
		Providers: map[string]provtable.Provider{"acme": {Name: "acme", Lane: "acme", Cmd: "true"}},
		Fetchers: map[string]Fetcher{
			"acme": func(context.Context, Credential) ([]Line, error) { return nil, ErrLoginExpired },
		},
		Now: func() time.Time { return testNow },
	}
}

// TestMachineDeclaredInactive: an [[inactive]] entry ends the matching rows of
// Builtin.Machine on every path, and leaves every other row as it was.
func TestMachineDeclaredInactive(t *testing.T) {
	zaiCred := func(t *testing.T) CredentialSource {
		return tokenSource(t, t.TempDir(), "zai", "zai-token")
	}
	zaiBuiltin := func(t *testing.T, fetch Fetcher, entries ...inactiveEntry) *Builtin {
		return &Builtin{
			Settings: Settings{
				Credentials: map[string]map[string]CredentialSource{
					"zai": {"pi": zaiCred(t)},
				},
				inactive: entries,
			},
			Fetchers: map[string]Fetcher{"zai": fetch},
			Now:      func() time.Time { return testNow },
		}
	}
	failingZai := func(context.Context, Credential) ([]Line, error) {
		return nil, errors.New("boom")
	}

	for _, tc := range []struct {
		name     string
		build    func(t *testing.T) *Builtin
		lane     string
		want     []string
		ended    []bool
		wantPlan string
		wantName string
	}{
		{
			name: "entry without harness ends a failed read",
			build: func(t *testing.T) *Builtin {
				return zaiBuiltin(t, failingZai, inactiveEntry{Provider: "zai"})
			},
			lane:  "zai",
			want:  []string{"lane=zai account=pi window=5h used=- limit=- resets=- read_at=- source=- state=unknown reason=not-subscribed"},
			ended: []bool{true},
		},
		{
			name: "entry without harness spares a working read",
			build: func(t *testing.T) *Builtin {
				return zaiBuiltin(t, func(_ context.Context, c Credential) ([]Line, error) {
					return zaiReading(c, ""), nil
				}, inactiveEntry{Provider: "zai"})
			},
			lane:  "zai",
			want:  []string{"lane=zai account=pi window=5h used=25 limit=100 resets=2026-11-22T05:00:00Z read_at=2026-11-22T04:00:00Z source=api state=ok"},
			ended: []bool{false},
		},
		{
			name: "plan match ends the row",
			build: func(t *testing.T) *Builtin {
				return zaiBuiltin(t, func(_ context.Context, c Credential) ([]Line, error) {
					return zaiReading(c, "Pro"), nil
				}, inactiveEntry{Provider: "zai", Plan: "pro"})
			},
			lane:     "zai",
			want:     []string{"lane=zai account=pi window=5h used=- limit=- resets=- read_at=- source=- state=unknown reason=not-subscribed"},
			ended:    []bool{true},
			wantPlan: "Pro",
			wantName: "Org",
		},
		{
			name: "other plan stays",
			build: func(t *testing.T) *Builtin {
				return zaiBuiltin(t, func(_ context.Context, c Credential) ([]Line, error) {
					return zaiReading(c, "Max"), nil
				}, inactiveEntry{Provider: "zai", Plan: "Pro"})
			},
			lane:     "zai",
			want:     []string{"lane=zai account=pi window=5h used=25 limit=100 resets=2026-11-22T05:00:00Z read_at=2026-11-22T04:00:00Z source=api state=ok"},
			ended:    []bool{false},
			wantPlan: "Max",
			wantName: "Org",
		},
		{
			name: "command provider ends on a harness-less entry",
			build: func(t *testing.T) *Builtin {
				return acmeBuiltin(inactiveEntry{Provider: "acme"})
			},
			lane:  "acme",
			want:  []string{"lane=acme account=cmd window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=not-subscribed"},
			ended: []bool{true},
		},
		{
			name: "command provider ignores a harness entry",
			build: func(t *testing.T) *Builtin {
				return acmeBuiltin(inactiveEntry{Provider: "acme", Harness: "pi"})
			},
			lane:  "acme",
			want:  []string{"lane=acme account=cmd window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=login-expired"},
			ended: []bool{false},
		},
		{
			name: "named accounts end only the matching account",
			build: func(t *testing.T) *Builtin {
				home := t.TempDir()
				s := Settings{
					Accounts: map[string]map[string]CredentialSource{
						"openai": {
							"A": tokenSource(t, home, "a", "a-token"),
							"B": tokenSource(t, home, "b", "b-token"),
						},
					},
					Credentials: map[string]map[string]CredentialSource{
						"openai": {"pi-b": tokenSource(t, home, "pib", "b-token")},
					},
					inactive: []inactiveEntry{{Provider: "openai", Harness: "pi-b"}},
				}
				return &Builtin{
					Settings: s,
					Fetchers: map[string]Fetcher{"openai": func(_ context.Context, c Credential) ([]Line, error) {
						if c.Account == "B" {
							return nil, errors.New("boom")
						}
						return openAIReading(c), nil
					}},
					Now: func() time.Time { return testNow },
				}
			},
			lane: "openai",
			want: []string{
				"lane=openai account=A window=5h used_pct=25.0 resets=2026-11-22T05:00:00Z read_at=2026-11-22T04:00:00Z source=api state=ok",
				"lane=openai account=B window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=not-subscribed",
			},
			ended: []bool{false, true},
		},
		{
			name: "two harnesses on one account make one ended row",
			build: func(t *testing.T) *Builtin {
				home := t.TempDir()
				s := Settings{
					Credentials: map[string]map[string]CredentialSource{
						"zai": {
							"pi":   tokenSource(t, home, "pi", "shared"),
							"pi-b": tokenSource(t, home, "pib", "shared"),
						},
					},
					inactive: []inactiveEntry{{Provider: "zai", Harness: "pi-b"}},
				}
				return &Builtin{
					Settings: s,
					Fetchers: map[string]Fetcher{"zai": failingZai},
					Now:      func() time.Time { return testNow },
				}
			},
			lane:  "zai",
			want:  []string{"lane=zai account=pi window=5h used=- limit=- resets=- read_at=- source=- state=unknown reason=not-subscribed"},
			ended: []bool{true},
		},
		{
			name: "unreadable harness login ends no account",
			build: func(t *testing.T) *Builtin {
				home := t.TempDir()
				s := Settings{
					Accounts: map[string]map[string]CredentialSource{
						"openai": {
							"A": tokenSource(t, home, "a", "a-token"),
							"B": tokenSource(t, home, "b", "b-token"),
						},
					},
					Credentials: map[string]map[string]CredentialSource{
						"openai": {"pi-b": {File: filepath.Join(home, "missing.json"), Token: "access"}},
					},
					inactive: []inactiveEntry{{Provider: "openai", Harness: "pi-b"}},
				}
				return &Builtin{
					Settings: s,
					Fetchers: map[string]Fetcher{"openai": func(_ context.Context, c Credential) ([]Line, error) {
						if c.Account == "B" {
							return nil, errors.New("boom")
						}
						return openAIReading(c), nil
					}},
					Now: func() time.Time { return testNow },
				}
			},
			lane: "openai",
			want: []string{
				"lane=openai account=A window=5h used_pct=25.0 resets=2026-11-22T05:00:00Z read_at=2026-11-22T04:00:00Z source=api state=ok",
				"lane=openai account=B window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=error",
			},
			ended: []bool{false, false},
		},
		{
			name: "claude config dir matches a named account",
			build: func(t *testing.T) *Builtin {
				home := t.TempDir()
				dir := filepath.Join(home, "profile")
				s := Settings{
					Accounts: map[string]map[string]CredentialSource{
						"anthropic": {"A": {ConfigDirs: []string{dir}}},
					},
					Credentials: map[string]map[string]CredentialSource{
						"anthropic": {"claude": {ConfigDirs: []string{dir + string(filepath.Separator)}}},
					},
					inactive: []inactiveEntry{{Provider: "anthropic", Harness: "claude"}},
				}
				return &Builtin{
					Settings: s,
					Fetchers: map[string]Fetcher{
						"anthropic": func(context.Context, Credential) ([]Line, error) { return nil, errors.New("boom") },
					},
					Now: func() time.Time { return testNow },
				}
			},
			lane:  "claude",
			want:  []string{"lane=claude account=A window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=not-subscribed"},
			ended: []bool{true},
		},
		{
			name: "cmd override applies no entries",
			build: func(t *testing.T) *Builtin {
				home := t.TempDir()
				s := Settings{
					Cmd: "echo 42",
					Credentials: map[string]map[string]CredentialSource{
						"zai": {"pi": tokenSource(t, home, "pi", "tok")},
					},
					inactive: []inactiveEntry{{Provider: "zai"}},
				}
				return &Builtin{
					Settings: s,
					Fetchers: map[string]Fetcher{"zai": failingZai},
					Now:      func() time.Time { return testNow },
				}
			},
			lane:  "zai",
			want:  []string{"lane=zai account=pi window=5h used=- limit=- resets=- read_at=- source=- state=unknown reason=error"},
			ended: []bool{false},
		},
		{
			name: "no reader ends on a harness-less entry",
			build: func(t *testing.T) *Builtin {
				return &Builtin{
					Settings:  Settings{inactive: []inactiveEntry{{Provider: "noreal"}}},
					Providers: map[string]provtable.Provider{"noreal": {Name: "noreal", Lane: "noreal"}},
					Fetchers:  map[string]Fetcher{},
					Now:       func() time.Time { return testNow },
				}
			},
			lane:  "noreal",
			want:  []string{"lane=noreal account=- window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=not-subscribed"},
			ended: []bool{true},
		},
		{
			name: "no harness ends on a harness-less entry",
			build: func(t *testing.T) *Builtin {
				return &Builtin{
					Settings:  Settings{inactive: []inactiveEntry{{Provider: "empty"}}},
					Providers: map[string]provtable.Provider{"empty": {Name: "empty", Lane: "empty"}},
					Fetchers:  map[string]Fetcher{"empty": failingZai},
					Now:       func() time.Time { return testNow },
				}
			},
			lane:  "empty",
			want:  []string{"lane=empty account=- window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=not-subscribed"},
			ended: []bool{true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines := machineFor(tc.build(t), tc.lane)
			var got []string
			var ended []bool
			for _, l := range lines {
				got = append(got, l.String())
				ended = append(ended, l.Ended)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("rows = %q, want %q", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("row %d = %q, want %q", i, got[i], tc.want[i])
				}
				if ended[i] != tc.ended[i] {
					t.Errorf("row %d Ended = %v, want %v", i, ended[i], tc.ended[i])
				}
			}
			if len(lines) == 0 {
				return
			}
			if tc.wantPlan != "" && lines[0].Plan != tc.wantPlan {
				t.Errorf("Plan = %q, want %q", lines[0].Plan, tc.wantPlan)
			}
			if tc.wantName != "" && lines[0].Name != tc.wantName {
				t.Errorf("Name = %q, want %q", lines[0].Name, tc.wantName)
			}
		})
	}
}
