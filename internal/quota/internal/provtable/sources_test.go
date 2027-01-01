package provtable

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSourcesExpandHome(t *testing.T) {
	home := filepath.FromSlash("/h")
	got, err := Sources(home)
	if err != nil {
		t.Fatal(err)
	}
	piModels := filepath.Join(home, ".pi", "agent", "models.json")
	piAuth := filepath.Join(home, ".pi", "agent", "auth.json")
	codexAuth := filepath.Join(home, ".codex", "auth.json")
	want := map[string]map[string]Source{
		"kenari": {"pi": {File: piModels, Token: "providers.kenari.apiKey", PiKey: true}},
		"zai":    {"pi": {File: piModels, Token: "providers.zai.apiKey", PiKey: true}},
		"openai": {
			"pi":    {File: piAuth, Token: "openai.access", Expires: "openai.expires", TypeAt: "openai.type", TryFirst: "codex"},
			"codex": {File: codexAuth, Token: "tokens.access_token", AccountIDAt: "tokens.account_id"},
		},
		"anthropic": {"claude": {ConfigDirs: []string{filepath.Join(home, ".claude")}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Sources = %+v\nwant %+v", got, want)
	}
}

func TestCheckSourceRefuses(t *testing.T) {
	file := Source{File: "f", Token: "a.b"}
	if err := checkSource(map[string]Source{"pi": file}, "pi"); err != nil {
		t.Fatalf("base row: %v", err)
	}
	for _, tc := range []struct {
		name string
		rows map[string]Source
		want string
	}{
		{"no kind", map[string]Source{"pi": {}}, "exactly one of file"},
		{"two kinds", map[string]Source{"pi": {File: "f", Token: "t", Env: "K"}}, "exactly one of file"},
		{"token without file", map[string]Source{"pi": {Env: "K", Token: "t"}}, "go with file only"},
		{"pi_key without file", map[string]Source{"pi": {KeyFile: "k", PiKey: true}}, "go with file only"},
		{"expires without file", map[string]Source{"pi": {Env: "K", Expires: "e"}}, "go with file only"},
		{"type without file", map[string]Source{"pi": {Env: "K", TypeAt: "t"}}, "go with file only"},
		{"account_id without file", map[string]Source{"pi": {Env: "K", AccountIDAt: "a"}}, "go with file only"},
		{"bad token path", map[string]Source{"pi": {File: "f", Token: ".t"}}, `token ".t"`},
		{"bad expires path", map[string]Source{"pi": {File: "f", Token: "t", Expires: "a..b"}}, `expires "a..b"`},
		{"bad account_id path", map[string]Source{"pi": {File: "f", Token: "t", AccountIDAt: "a."}}, `account_id "a."`},
		{"file without token", map[string]Source{"pi": {File: "f"}}, `token ""`},
		{"bad type path", map[string]Source{"pi": {File: "f", Token: "t", TypeAt: "a."}}, `type "a."`},
		{"empty config dir", map[string]Source{"pi": {ConfigDirs: []string{""}}}, "config_dirs"},
		{"try_first itself", map[string]Source{"pi": {File: "f", Token: "t", TryFirst: "pi"}}, `try_first "pi"`},
		{"try_first missing", map[string]Source{"pi": {File: "f", Token: "t", TryFirst: "codex"}}, `try_first "codex"`},
		{"try_first chain", map[string]Source{"pi": {File: "f", Token: "t", TryFirst: "codex"}, "codex": {File: "f", Token: "t", TryFirst: "x"}, "x": file}, `try_first "codex"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkSource(tc.rows, "pi"); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("checkSource = %v, want an error with %q", err, tc.want)
			}
		})
	}
}
