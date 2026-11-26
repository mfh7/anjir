package quota

import "github.com/mfh7/anjir/v2/internal/quota/internal/provtable"

// DefaultSources returns every built-in credential source, the
// [source.<provider>.<harness>] rows of the embedded providers.toml, with a
// leading "~/" of each path expanded against home: pi's models.json and
// auth.json, the Codex CLI's login and the default Claude Code profile. The
// table is compiled in and its tests load it, so a table that does not load
// is a build defect and panics, as template.Must does.
func DefaultSources(home string) Builtins {
	rows, err := provtable.Sources(home)
	if err != nil {
		panic("quota: built-in credential sources: " + err.Error())
	}
	out := Builtins{}
	for provider, harnesses := range rows {
		out[provider] = map[string]CredentialSource{}
		for harness, r := range harnesses {
			out[provider][harness] = CredentialSource{
				File: r.File, Token: r.Token, Expires: r.Expires, KeyFile: r.KeyFile, Env: r.Env,
				ConfigDirs: r.ConfigDirs, PiKey: r.PiKey, TypeAt: r.TypeAt, AccountIDAt: r.AccountIDAt,
				TryFirst: r.TryFirst,
			}
		}
	}
	return out
}
