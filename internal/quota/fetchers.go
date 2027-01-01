package quota

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"reflect"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/claude"
	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
	"github.com/mfh7/anjir/v2/internal/quota/internal/liveness"
	"github.com/mfh7/anjir/v2/internal/quota/internal/openai"
	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

// OpenAIFetcher reads the ChatGPT usage endpoint with the credential's token and
// account id, with the Codex rollout fallback of codexRollout. A nil client
// means httpget's client with a 15 second timeout.
func OpenAIFetcher(client *http.Client, url, sessions string) Fetcher {
	return codexRollout(func(ctx context.Context, c Credential) ([]Line, error) {
		windows, err := openai.Read(ctx, client, url, c.Token, c.AccountID)
		if err != nil {
			return nil, err
		}
		return openAILines(windows, c.Account, time.Now(), "api"), nil
	}, sessions)
}

// codexRollout wraps the openai reader api: a codex lane whose read fails falls
// back to the Codex CLI's newest rollout under sessions, the CLI's own record,
// as a stale reading; no other harness reads it. A rollout of the wrong shape
// is the error; no rollout at all leaves api's error. Each rollout line keeps
// api's error, so a quota gate can still see a refused own login (Read).
func codexRollout(api Fetcher, sessions string) Fetcher {
	return func(ctx context.Context, c Credential) ([]Line, error) {
		lines, err := api(ctx, c)
		if err == nil || c.Harness != "codex" || sessions == "" {
			return lines, err
		}
		windows, readAt, rolloutErr := openai.ReadRollout(sessions)
		if rolloutErr != nil {
			if errors.Is(rolloutErr, httpget.ErrShape) {
				return nil, rolloutErr
			}
			return nil, err
		}
		lines = openAILines(windows, c.Account, readAt, "rollout")
		for i := range lines {
			lines[i].apiErr = err
		}
		return lines, nil
	}
}

// openAILines turns the windows of one read into lines of the openai lane.
func openAILines(windows []openai.Window, account string, readAt time.Time, source string) []Line {
	lines := make([]Line, 0, len(windows))
	for _, w := range windows {
		lines = append(lines, Line{
			Lane:       "openai",
			Account:    account,
			Window:     w.Name,
			UsedPct:    w.UsedPct,
			HasUsedPct: true,
			Resets:     w.Resets,
			ReadAt:     readAt,
			Source:     source,
		})
	}
	return lines
}

// AnthropicFetcher reads the Anthropic usage endpoint with a claude lane's
// login: the credential's own token when quota.toml gives one, else the login
// of the profile in its config dir, read from the Keychain item or the
// credentials file. It does not ask the profile endpoint first. defaultDir is
// the profile claude runs by default, the one with the plain Keychain item. A
// nil client means httpget's client with a 15 second timeout.
func AnthropicFetcher(client *http.Client, url, defaultDir string, kc claude.Keychain) Fetcher {
	return claudeLogin(claudeAPI(client, url), defaultDir, kc, nil)
}

// AnthropicGatedFetcher reads as AnthropicFetcher, and first asks the profile
// endpoint through the gate: one profile GET per profile per 6 hours (v1's
// default_fetchers, quota_lib.py:960-985), the answer kept in the gate's
// liveness file. Only a credential with a config dir is gated; a token from a
// quota.toml table reads without the gate.
func AnthropicGatedFetcher(client *http.Client, url, defaultDir string, kc claude.Keychain, gate ClaudeGate) Fetcher {
	return claudeLogin(claudeAPI(client, url), defaultDir, kc, &gate)
}

// claudeAPI reads the Anthropic usage endpoint at url with the credential's
// token, with the claude package's own parser.
func claudeAPI(client *http.Client, url string) Fetcher {
	return func(ctx context.Context, c Credential) ([]Line, error) {
		windows, err := claude.Read(ctx, client, url, c.Token)
		if err != nil {
			return nil, err
		}
		readAt := time.Now()
		lines := make([]Line, 0, len(windows))
		for _, w := range windows {
			lines = append(lines, Line{
				Lane:       "claude",
				Account:    c.Account,
				Window:     w.Name,
				UsedPct:    w.UsedPct,
				HasUsedPct: true,
				Resets:     w.Resets,
				ReadAt:     readAt,
				Source:     "api",
			})
		}
		return lines, nil
	}
}

// claudeLogin wraps api: a credential without a token takes the login of its
// profile, and a non-nil gate stops a not usable account before api's GET. The
// plan and organization names of the gate's profile answer go on every line
// api returns, and ride on its error (shownError) for the failed line.
func claudeLogin(api Fetcher, defaultDir string, kc claude.Keychain, gate *ClaudeGate) Fetcher {
	return func(ctx context.Context, c Credential) ([]Line, error) {
		if c.Token == "" {
			isDefault := filepath.Clean(c.ConfigDir) == filepath.Clean(defaultDir)
			login, err := claude.Login(ctx, c.ConfigDir, isDefault, kc, time.Now())
			if err != nil {
				switch {
				case errors.Is(err, claude.ErrExpired):
					expired := errf(ErrLoginExpired, err, "%v", err)
					if gate.storedNotUsable(c.ConfigDir) {
						return nil, endedLoginError{err: expired}
					}
					return nil, expired
				case errors.Is(err, claude.ErrNoProfile), errors.Is(err, claude.ErrNoLogin):
					return nil, errf(ErrNoKey, err, "%v", err)
				}
				return nil, err
			}
			c.Token = login
		}
		plan, org, err := gate.check(ctx, c, c.Token)
		if err != nil {
			return nil, err
		}
		plan, org = PlanName(plan), OrgName(org)
		lines, err := api(ctx, c)
		if err != nil && (plan != "" || org != "") {
			return lines, &shownError{err: err, plan: plan, name: org}
		}
		for i := range lines {
			if plan != "" {
				lines[i].Plan = plan
			}
			lines[i].Name = org
		}
		return lines, err
	}
}

// shownError is a read error of an account whose plan and display name are
// known, so its failed line can still show them (failedLine).
type shownError struct {
	err        error
	plan, name string
}

func (e *shownError) Error() string { return e.err.Error() }
func (e *shownError) Unwrap() error { return e.err }

// DefaultFetchers returns one live fetcher per provider of the embedded
// provider table (tableFetchers).
func DefaultFetchers(home string) map[string]Fetcher {
	tables, err := provtable.Defaults()
	return tableFetchers(home, tables, err)
}

// tableFetchers returns one live fetcher per provider of tables, each read
// with the generic engine. The openai one falls back to the rollouts of home's
// Codex CLI on a codex lane (codexRollout); the anthropic one reads the login
// of the default Claude profile under home, after the gate asks that profile's
// plan, and shares its usage answer in home's claude-usage.json when the
// anthropic table is the embedded one. The four built-in names get a fetcher
// even when tables lack them, so a table that does not load still names its
// error on their lanes.
func tableFetchers(home string, tables map[string]provtable.Provider, err error) map[string]Fetcher {
	out := map[string]Fetcher{}
	for name, p := range tables {
		if p.Cmd != "" {
			out[name] = cmdFetcher(p, nil)
			continue
		}
		out[name] = builtinTableFetcher(tables, err, name)
	}
	// A built-in name a command table replaced keeps its command fetcher.
	builtin := func(name string, f Fetcher) {
		if tables[name].Cmd == "" {
			out[name] = f
		}
	}
	builtin("anthropic", claudeLogin(sharedAnthropicFetcher(home, tables, err), filepath.Join(home, ".claude"),
		claude.SystemKeychain, &ClaudeGate{URL: claude.ProfileURL, Path: liveness.Path(home)}))
	builtin("kenari", builtinTableFetcher(tables, err, "kenari"))
	builtin("openai", codexRollout(builtinTableFetcher(tables, err, "openai"), filepath.Join(home, ".codex", "sessions")))
	builtin("zai", builtinTableFetcher(tables, err, "zai"))
	return out
}

// sharedAnthropicFetcher wraps the built-in anthropic table fetcher in the
// shared usage cache only when the table is the embedded one. A
// [provider.anthropic] table from quota.toml that differs from the embedded
// table reads through unchanged, as every other table does.
func sharedAnthropicFetcher(home string, tables map[string]provtable.Provider, err error) Fetcher {
	f := builtinTableFetcher(tables, err, "anthropic")
	defaults, derr := provtable.Defaults()
	p, ok := tables["anthropic"]
	if err != nil || derr != nil || !ok || !reflect.DeepEqual(p, defaults["anthropic"]) {
		return f
	}
	return sharedUsage(f, home, nil)
}

// NewBuiltin returns the built-in reader of one user home: pi's login, the
// Codex CLI's login and the default Claude Code profile as the credential
// sources, and a live fetcher per provider of s.Providers, the embedded table
// when s has none.
func NewBuiltin(home string, s Settings) *Builtin {
	if s.Providers == nil {
		return &Builtin{Settings: s, Sources: DefaultSources(home), Fetchers: DefaultFetchers(home)}
	}
	return &Builtin{Settings: s, Sources: DefaultSources(home), Fetchers: tableFetchers(home, s.Providers, nil), Providers: s.Providers}
}
