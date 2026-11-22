package quota

import (
	"os"
	"path/filepath"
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

func TestPiSourcesShape(t *testing.T) {
	home := "/h"
	got := PiSources(home)
	if len(got) != 3 {
		t.Fatalf("got %d providers, want kenari, zai and openai only: %v", len(got), got)
	}
	models := filepath.Join(home, ".pi", "agent", "models.json")
	for _, provider := range []string{"kenari", "zai"} {
		if len(got[provider]) != 1 {
			t.Fatalf("%s: got %v, want pi only", provider, got[provider])
		}
		want := CredentialSource{File: models, Token: "providers." + provider + ".apiKey", PiKey: true}
		if src, ok := got[provider]["pi"]; !ok || !sameSource(src, want) {
			t.Fatalf("%s.pi = %+v, want %+v", provider, src, want)
		}
	}
	if len(got["openai"]) != 1 {
		t.Fatalf("openai: got %v, want pi only", got["openai"])
	}
	src, ok := got["openai"]["pi"]
	if !ok {
		t.Fatalf("openai: no pi source: %v", got["openai"])
	}
	want := CredentialSource{
		File:    filepath.Join(home, ".pi", "agent", "auth.json"),
		Token:   "openai.access",
		Expires: "openai.expires",
		TypeAt:  "openai.type",
	}
	if !sameSource(src, want) {
		t.Fatalf("openai.pi = %+v, want %+v", src, want)
	}
	if src.PiKey || src.AccountIDAt != "" {
		t.Fatalf("openai.pi = %+v, want no PiKey and no account id path", src)
	}
}

func TestCodexSourcesShape(t *testing.T) {
	home := "/h"
	got := CodexSources(home)
	if len(got) != 1 || len(got["openai"]) != 1 {
		t.Fatalf("got %v, want openai.codex only", got)
	}
	src, ok := got["openai"]["codex"]
	if !ok {
		t.Fatalf("openai: no codex source: %v", got["openai"])
	}
	want := CredentialSource{
		File:        filepath.Join(home, ".codex", "auth.json"),
		Token:       "tokens.access_token",
		AccountIDAt: "tokens.account_id",
	}
	if !sameSource(src, want) {
		t.Fatalf("openai.codex = %+v, want %+v", src, want)
	}
	if src.Expires != "" || src.TypeAt != "" {
		t.Fatalf("openai.codex = %+v, want no expiry and no type path", src)
	}

	all := DefaultSources(home)
	if len(all) != 3 {
		t.Fatalf("got %d providers, want kenari, zai and openai only: %v", len(all), all)
	}
	for _, provider := range []string{"kenari", "zai"} {
		wantPi := CredentialSource{File: filepath.Join(home, ".pi", "agent", "models.json"), Token: "providers." + provider + ".apiKey", PiKey: true}
		if len(all[provider]) != 1 || !sameSource(all[provider]["pi"], wantPi) {
			t.Fatalf("default %s = %v, want the pi source", provider, all[provider])
		}
	}
	if len(all["openai"]) != 2 || !sameSource(all["openai"]["codex"], want) {
		t.Fatalf("default openai = %v, want codex and pi", all["openai"])
	}
	if pi, ok := all["openai"]["pi"]; !ok || pi.Token != "openai.access" {
		t.Fatalf("default openai = %v, want the pi source too", all["openai"])
	}
	for provider, harnesses := range all {
		for harness := range harnesses {
			switch {
			case provider == "openai" && (harness == "codex" || harness == "pi"):
			case (provider == "kenari" || provider == "zai") && harness == "pi":
			default:
				t.Fatalf("default sources carry %s.%s, want openai.codex, openai.pi, kenari.pi and zai.pi", provider, harness)
			}
		}
	}
}
