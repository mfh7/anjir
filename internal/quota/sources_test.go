package quota

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// writePiModels writes pi's models.json under home and returns its path.
func writePiModels(t *testing.T, home, doc string) string {
	t.Helper()
	path := filepath.Join(home, ".pi", "agent", "models.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	return writeFixture(t, path, doc)
}

// sameSource reports whether two sources carry the same values, the config
// dirs included (a slice keeps the struct out of ==).
func sameSource(got, want CredentialSource) bool {
	return got.File == want.File && got.Token == want.Token && got.Expires == want.Expires &&
		got.KeyFile == want.KeyFile && got.Env == want.Env && got.PiKey == want.PiKey &&
		got.TypeAt == want.TypeAt && got.AccountIDAt == want.AccountIDAt &&
		strings.Join(got.ConfigDirs, "\x00") == strings.Join(want.ConfigDirs, "\x00")
}

// TestDefaultSourcesShape: the built-in sources are the source rows of the
// embedded table, each path expanded against home, and pi's openai entry tries
// the Codex CLI's login first.
func TestDefaultSourcesShape(t *testing.T) {
	home := "/h"
	models := filepath.Join(home, ".pi", "agent", "models.json")
	want := Builtins{
		"kenari": {"pi": {File: models, Token: "providers.kenari.apiKey", PiKey: true}},
		"zai":    {"pi": {File: models, Token: "providers.zai.apiKey", PiKey: true}},
		"openai": {
			"pi":    {File: filepath.Join(home, ".pi", "agent", "auth.json"), Token: "openai.access", Expires: "openai.expires", TypeAt: "openai.type", TryFirst: "codex"},
			"codex": {File: filepath.Join(home, ".codex", "auth.json"), Token: "tokens.access_token", AccountIDAt: "tokens.account_id"},
		},
		"anthropic": {"claude": {ConfigDirs: []string{filepath.Join(home, ".claude")}}},
	}
	if got := DefaultSources(home); !reflect.DeepEqual(got, want) {
		t.Fatalf("DefaultSources = %+v\nwant %+v", got, want)
	}
}

// TestLaneLookupTryFirstFromSource: the harness a lane tries first is the
// TryFirst of the pair's built-in source, for any provider, and a source
// without it reads the lane's own login.
func TestLaneLookupTryFirstFromSource(t *testing.T) {
	env := map[string]string{"KENARI_PI": "own", "KENARI_X": "first"}
	b := &Builtin{
		Sources: Builtins{"kenari": {"pi": {Env: "KENARI_PI", TryFirst: "x"}, "x": {Env: "KENARI_X"}}},
		Getenv:  func(k string) string { return env[k] },
		Now:     fixedNow,
	}
	lc, err := b.laneLookup("kenari", "pi")
	if err != nil || lc.borrowed != "x" || len(lc.creds) != 1 || lc.creds[0].Token != "first" {
		t.Fatalf("kenari pi = %+v, %v; want the x login first", lc, err)
	}
	lc, err = b.laneLookup("kenari", "x")
	if err != nil || lc.borrowed != "" || len(lc.creds) != 1 || lc.creds[0].Token != "first" {
		t.Fatalf("kenari x = %+v, %v; want x's own login, no try_first in its source", lc, err)
	}
}
