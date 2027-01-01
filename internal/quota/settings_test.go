package quota

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeQuotaFile writes the per-user quota file of home and returns its path.
func writeQuotaFile(t *testing.T, home, text string) string {
	t.Helper()
	path := SettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadSettingsMissingFile(t *testing.T) {
	s, warnings, err := LoadSettings(t.TempDir())
	if err != nil || len(warnings) != 0 {
		t.Fatalf("got warnings %v, err %v, want none", warnings, err)
	}
	if s.Cmd != "" || len(s.Credentials) != 0 {
		t.Fatalf("got %+v, want empty settings", s)
	}
}

func TestLoadSettingsShape(t *testing.T) {
	home := t.TempDir()
	writeQuotaFile(t, home, `
cmd = "echo 42"

[credential.openai.pi]
file = "~/tok.json"
token = "openai.access"
expires = "openai.expires"

[credential.kenari.opencode]
key_file = "~/kenari.key"

[credential.zai.pi]
env = "ZAI_KEY"

[credential.anthropic.claude]
config_dirs = ["~/.claude", "/abs/dir"]
`)
	s, warnings, err := LoadSettings(home)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("got warnings %v, err %v, want none", warnings, err)
	}
	if s.Cmd != "echo 42" {
		t.Errorf("cmd = %q, want echo 42", s.Cmd)
	}
	want := map[string]map[string]CredentialSource{
		"openai": {"pi": {
			File:    filepath.Join(home, "tok.json"),
			Token:   "openai.access",
			Expires: "openai.expires",
		}},
		"kenari": {"opencode": {KeyFile: filepath.Join(home, "kenari.key")}},
		"zai":    {"pi": {Env: "ZAI_KEY"}},
		"anthropic": {"claude": {
			ConfigDirs: []string{filepath.Join(home, ".claude"), "/abs/dir"},
		}},
	}
	if len(s.Credentials) != len(want) {
		t.Fatalf("got %d providers, want %d", len(s.Credentials), len(want))
	}
	for provider, harnesses := range want {
		if got := len(s.Credentials[provider]); got != len(harnesses) {
			t.Errorf("got %d harnesses under %s, want %d", got, provider, len(harnesses))
		}
		for harness, src := range harnesses {
			got, ok := s.Credentials[provider][harness]
			if !ok {
				t.Errorf("missing [credential.%s.%s]", provider, harness)
				continue
			}
			if got.File != src.File || got.Token != src.Token || got.Expires != src.Expires || got.KeyFile != src.KeyFile || got.Env != src.Env || !slices.Equal(got.ConfigDirs, src.ConfigDirs) {
				t.Errorf("[credential.%s.%s] = %+v, want %+v", provider, harness, got, src)
			}
		}
	}
}

func TestLoadSettingsUnknownKeyWarns(t *testing.T) {
	home := t.TempDir()
	path := writeQuotaFile(t, home, `
cmd = "echo 42"
foo = "bar"

[credential.openai.pi]
file = "tok.json"
token = "openai.access"
tokn = "x"
`)
	s, warnings, err := LoadSettings(home)
	if err != nil {
		t.Fatalf("want warnings only, got error %v", err)
	}
	if s.Cmd != "echo 42" {
		t.Errorf("cmd = %q, want the file's value despite the warnings", s.Cmd)
	}
	want := []string{
		`path: unknown key "foo" at the top level: it takes cmd, [credential.<provider>.<harness>], [account.<provider>.<name>], [provider.<name>] and [[inactive]]`,
		`path: unknown key "tokn" in [credential.openai.pi]: it takes file, token, expires, type, account_id, key_file, env or config_dirs`,
	}
	for i := range want {
		want[i] = strings.Replace(want[i], "path:", path+":", 1)
	}
	slices.Sort(want)
	if !slices.Equal(warnings, want) {
		t.Fatalf("warnings = %q, want %q", warnings, want)
	}

	writeQuotaFile(t, home, "cmd = ")
	if _, _, err := LoadSettings(home); err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("syntax error: got %v, want an error naming %s", err, path)
	}
}

// TestSettingsHasReader: the override command reads every name; without it the
// provider table gives its names, the built-in tables apply when the file is
// absent, and a table the load left out with a warning does not count.
func TestSettingsHasReader(t *testing.T) {
	missing, _, err := LoadSettings(t.TempDir())
	if err != nil {
		t.Fatalf("LoadSettings missing: %v", err)
	}
	for _, provider := range []string{"anthropic", "openai", "kenari", "zai"} {
		if !missing.HasReader(provider) {
			t.Errorf("no file: HasReader(%q) = false, want true", provider)
		}
	}
	if missing.HasReader("qwencloud") {
		t.Error("no file: HasReader(qwencloud) = true, want false")
	}

	home := t.TempDir()
	writeQuotaFile(t, home, "[provider.qwen]\nlane = \"qwen\"\ncmd = \"false\"\n")
	withQwen, warnings, err := LoadSettings(home)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("with qwen: warnings %v, err %v, want none", warnings, err)
	}
	if !withQwen.HasReader("qwen") {
		t.Error("with qwen: HasReader(qwen) = false, want true")
	}
	if withQwen.HasReader("qwencloud") {
		t.Error("with qwen: HasReader(qwencloud) = true, want false")
	}

	bad := t.TempDir()
	writeQuotaFile(t, bad, "[provider.qwen]\nlane = \"BAD!\"\n")
	leftOut, warnings, err := LoadSettings(bad)
	if err != nil || len(warnings) == 0 {
		t.Fatalf("with bad table: warnings %v, err %v, want a warning", warnings, err)
	}
	if leftOut.HasReader("qwen") {
		t.Error("a table left out with a warning counts as a reader")
	}

	cmd := t.TempDir()
	writeQuotaFile(t, cmd, "cmd = \"false\"\n")
	override, warnings, err := LoadSettings(cmd)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("with cmd: warnings %v, err %v, want none", warnings, err)
	}
	for _, provider := range []string{"qwencloud", "qwen", "any-name", "anthropic"} {
		if !override.HasReader(provider) {
			t.Errorf("with cmd: HasReader(%q) = false, want true", provider)
		}
	}
}
