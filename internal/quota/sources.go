package quota

import "path/filepath"

// PiSources returns the built-in credential sources: for each provider, the key
// pi itself uses for it, read from pi's models.json and resolved as pi resolves
// it. pi would take a stored auth.json credential before this file; that source
// is not read yet.
func PiSources(home string) Builtins {
	file := filepath.Join(home, ".pi", "agent", "models.json")
	return Builtins{
		"kenari": {"pi": {File: file, Token: "providers.kenari.apiKey", PiKey: true}},
		"zai":    {"pi": {File: file, Token: "providers.zai.apiKey", PiKey: true}},
	}
}
