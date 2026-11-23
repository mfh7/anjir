package quota

import "path/filepath"

// PiSources returns the built-in credential sources of a pi lane: for kenari
// and zai the key pi itself uses for it, read from pi's models.json and
// resolved as pi resolves it, and for openai the login pi stores in auth.json.
// pi would take a stored auth.json credential before models.json for the other
// two; that source is not read yet.
func PiSources(home string) Builtins {
	models := filepath.Join(home, ".pi", "agent", "models.json")
	auth := filepath.Join(home, ".pi", "agent", "auth.json")
	return Builtins{
		"kenari": {"pi": {File: models, Token: "providers.kenari.apiKey", PiKey: true}},
		"zai":    {"pi": {File: models, Token: "providers.zai.apiKey", PiKey: true}},
		"openai": {"pi": {File: auth, Token: "openai.access", Expires: "openai.expires", TypeAt: "openai.type"}},
	}
}

// CodexSources returns the built-in credential source of a codex lane: the
// Codex CLI's own login. That file carries no expiry, so a stale token shows
// up as a failed request, not as an expired login here.
func CodexSources(home string) Builtins {
	auth := filepath.Join(home, ".codex", "auth.json")
	return Builtins{
		"openai": {"codex": {File: auth, Token: "tokens.access_token", AccountIDAt: "tokens.account_id"}},
	}
}

// ClaudeSources returns the built-in credential source of a claude lane: the
// default Claude Code profile, which is the one with the plain Keychain item. A
// machine with more profiles names them in quota.toml config_dirs, which
// replaces this source whole.
func ClaudeSources(home string) Builtins {
	return Builtins{
		"anthropic": {"claude": {ConfigDirs: []string{filepath.Join(home, ".claude")}}},
	}
}

// DefaultSources returns every built-in source: pi's, the Codex CLI's and the
// default Claude Code profile's, merged per provider and harness.
func DefaultSources(home string) Builtins {
	out := PiSources(home)
	for _, extra := range []Builtins{CodexSources(home), ClaudeSources(home)} {
		for provider, harnesses := range extra {
			if out[provider] == nil {
				out[provider] = map[string]CredentialSource{}
			}
			for harness, src := range harnesses {
				out[provider][harness] = src
			}
		}
	}
	return out
}
