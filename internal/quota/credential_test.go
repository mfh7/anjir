package quota

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fixedNow is the clock every credential test looks at.
func fixedNow() time.Time { return time.Date(2026, 11, 22, 4, 0, 0, 0, time.UTC) }

// writeFixture writes one fixture file and returns its path.
func writeFixture(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// loadSettingsFor loads the quota file of home and fails the test on an error.
func loadSettingsFor(t *testing.T, home string) Settings {
	t.Helper()
	s, warnings, err := LoadSettings(home)
	if err != nil {
		t.Fatalf("load settings: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	return s
}

func TestLookupTableWinsNoCrossHarness(t *testing.T) {
	home := t.TempDir()
	writeFixture(t, filepath.Join(home, "tok.json"), `{"openai":{"access":"from-table"}}`)
	writeQuotaFile(t, home, "[credential.openai.pi]\nfile = \"~/tok.json\"\ntoken = \"openai.access\"\n")
	s := loadSettingsFor(t, home)
	builtin := Builtins{
		"openai": {"pi": {Env: "BUILTIN_OPENAI_KEY"}},
		"kenari": {"pi": {Env: "BUILTIN_KENARI_KEY"}},
	}
	env := map[string]string{"BUILTIN_OPENAI_KEY": "from-builtin", "BUILTIN_KENARI_KEY": "from-kenari"}
	getenv := func(name string) string { return env[name] }

	creds, err := s.Lookup("openai", "pi", builtin, getenv, fixedNow())
	if err != nil {
		t.Fatalf("pi: %v", err)
	}
	if len(creds) != 1 || creds[0].Token != "from-table" || creds[0].Account != "pi" {
		t.Fatalf("pi: got %+v, want the quota.toml token on account pi", creds)
	}

	// Without the table the built-in source of the same pair is used.
	if creds, err = (Settings{}).Lookup("kenari", "pi", builtin, getenv, fixedNow()); err != nil {
		t.Fatalf("builtin pi: %v", err)
	}
	if len(creds) != 1 || creds[0].Token != "from-kenari" {
		t.Fatalf("builtin pi: got %+v, want the built-in token", creds)
	}

	// Another harness's login is never taken: the openai.pi table and the
	// openai.pi built-in are both set, and neither answers for codex.
	_, err = s.Lookup("openai", "codex", builtin, getenv, fixedNow())
	if !errors.Is(err, ErrNoKey) {
		t.Fatalf("codex: got %v, want ErrNoKey", err)
	}
	if !strings.Contains(err.Error(), "[credential.openai.codex]") {
		t.Fatalf("codex: %v, want the missing table named", err)
	}
}

func TestLookupFileToken(t *testing.T) {
	now := fixedNow()
	const secret = "sk-test-secret"
	cases := []struct {
		name        string
		doc         string
		tokenPath   string
		expiresPath string
		wantToken   string
		wantExpires time.Time
		wantErr     error
		wantText    string
	}{
		{
			name:        "future epoch ms",
			doc:         fmt.Sprintf(`{"openai":{"access":%q,"expires":%d}}`, secret, now.Add(time.Hour).UnixMilli()),
			wantToken:   secret,
			wantExpires: now.Add(time.Hour),
		},
		{
			name:    "past epoch ms",
			doc:     fmt.Sprintf(`{"openai":{"access":%q,"expires":%d}}`, secret, now.Add(-time.Hour).UnixMilli()),
			wantErr: ErrLoginExpired,
		},
		{
			name:    "past epoch seconds",
			doc:     fmt.Sprintf(`{"openai":{"access":%q,"expires":%d}}`, secret, now.Add(-time.Hour).Unix()),
			wantErr: ErrLoginExpired,
		},
		{
			name:    "past RFC3339",
			doc:     `{"openai":{"access":"` + secret + `","expires":"2020-01-02T03:04:05Z"}}`,
			wantErr: ErrLoginExpired,
		},
		{
			name:    "zero",
			doc:     `{"openai":{"access":"` + secret + `","expires":0}}`,
			wantErr: ErrLoginExpired,
		},
		{
			name:     "not a time string",
			doc:      `{"openai":{"access":"` + secret + `","expires":"soon"}}`,
			wantErr:  ErrNoKey,
			wantText: "openai via pi: expires at openai.expires in FILE is not a time",
		},
		{
			name:     "an object",
			doc:      `{"openai":{"access":"` + secret + `","expires":{"at":1}}}`,
			wantErr:  ErrNoKey,
			wantText: "openai via pi: expires at openai.expires in FILE is not a time",
		},
		{
			name:     "a numeric string",
			doc:      `{"openai":{"access":"` + secret + `","expires":"1795000000000"}}`,
			wantErr:  ErrNoKey,
			wantText: "openai via pi: expires at openai.expires in FILE is not a time",
		},
		{
			name:     "null",
			doc:      `{"openai":{"access":"` + secret + `","expires":null}}`,
			wantErr:  ErrNoKey,
			wantText: "openai via pi: expires at openai.expires in FILE is not a time",
		},
		{
			name:     "a bool",
			doc:      `{"openai":{"access":"` + secret + `","expires":true}}`,
			wantErr:  ErrNoKey,
			wantText: "openai via pi: expires at openai.expires in FILE is not a time",
		},
		{
			name:        "no expires path",
			doc:         `{"openai":{"access":"` + secret + `"}}`,
			expiresPath: "openai.expires",
			wantToken:   secret,
		},
		{
			name:      "missing token path",
			doc:       `{"openai":{"access":"` + secret + `"}}`,
			tokenPath: "openai.nope",
			wantErr:   ErrNoKey,
			wantText:  "openai via pi: no token at openai.nope in FILE",
		},
		{
			name:     "not JSON",
			doc:      `{oops`,
			wantErr:  ErrNoKey,
			wantText: "openai via pi:",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			file := writeFixture(t, filepath.Join(home, "tok.json"), tc.doc)
			tokenPath := tc.tokenPath
			if tokenPath == "" {
				tokenPath = "openai.access"
			}
			body := fmt.Sprintf("[credential.openai.pi]\nfile = \"~/tok.json\"\ntoken = %q\n", tokenPath)
			if tc.expiresPath == "" {
				body += "expires = \"openai.expires\"\n"
			} else {
				body += fmt.Sprintf("expires = %q\n", tc.expiresPath)
			}
			writeQuotaFile(t, home, body)
			s := loadSettingsFor(t, home)

			creds, err := s.Lookup("openai", "pi", nil, nil, now)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got %v, want %v", err, tc.wantErr)
				}
				if tc.wantErr == ErrLoginExpired {
					if err.Error() != "openai via pi: login expired; run pi once" {
						t.Fatalf("got %q, want the M5 wording", err)
					}
				} else {
					want := strings.ReplaceAll(tc.wantText, "FILE", file)
					if !strings.Contains(err.Error(), want) {
						t.Fatalf("got %q, want it to contain %q", err, want)
					}
				}
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("the error text holds the token: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(creds) != 1 || creds[0].Token != tc.wantToken || creds[0].Account != "pi" {
				t.Fatalf("got %+v, want the token on account pi", creds)
			}
			if !creds[0].Expires.Equal(tc.wantExpires) {
				t.Fatalf("expires = %v, want %v", creds[0].Expires, tc.wantExpires)
			}
		})
	}
}

func TestLookupFileTokenOverCap(t *testing.T) {
	home := t.TempDir()
	big := strings.Repeat("x", maxCredentialFile+1)
	file := writeFixture(t, filepath.Join(home, "tok.json"), big)
	writeQuotaFile(t, home, "[credential.openai.pi]\nfile = \"~/tok.json\"\ntoken = \"openai.access\"\n")
	s := loadSettingsFor(t, home)

	_, err := s.Lookup("openai", "pi", nil, nil, fixedNow())
	if !errors.Is(err, ErrNoKey) {
		t.Fatalf("got %v, want ErrNoKey", err)
	}
	want := fmt.Sprintf("openai via pi: %s is over 1 MiB", file)
	if err.Error() != want {
		t.Fatalf("got %q, want %q", err, want)
	}
}

func TestLookupKeyFileEnvAPIKey(t *testing.T) {
	cases := []struct {
		name     string
		provider string
		harness  string
		table    string
		fixture  string
		fileName string
		env      map[string]string
		wantErr  error
		wantText string // the exact text, with FILE for the fixture path
		wantHas  string // a stable part instead, when G5 leaves the wording open
		wantTok  string
	}{
		{
			name: "key file trimmed", provider: "kenari", harness: "pi",
			table:    "[credential.kenari.pi]\nkey_file = \"~/kenari.key\"\n",
			fixture:  "  kenari-key\n",
			fileName: "kenari.key",
			wantTok:  "kenari-key",
		},
		{
			name: "empty key file", provider: "kenari", harness: "pi",
			table:    "[credential.kenari.pi]\nkey_file = \"~/kenari.key\"\n",
			fixture:  " \n",
			fileName: "kenari.key",
			wantErr:  ErrNoKey,
			wantHas:  "kenari via pi: key file FILE",
		},
		{
			name: "env set", provider: "zai", harness: "pi",
			table:   "[credential.zai.pi]\nenv = \"ZAI_KEY\"\n",
			env:     map[string]string{"ZAI_KEY": " zai-key "},
			wantTok: "zai-key",
		},
		{
			name: "env empty", provider: "zai", harness: "pi",
			table:    "[credential.zai.pi]\nenv = \"ZAI_KEY\"\n",
			env:      map[string]string{},
			wantErr:  ErrNoKey,
			wantText: "zai via pi: env ZAI_KEY is empty",
		},
		{
			name: "openai key file is an API key", provider: "openai", harness: "pi",
			table:    "[credential.openai.pi]\nkey_file = \"~/openai.key\"\n",
			fixture:  "sk-openai\n",
			fileName: "openai.key",
			wantErr:  ErrAPIKey,
			wantText: "openai via pi: api key, no plan quota",
		},
		{
			name: "anthropic env is an API key", provider: "anthropic", harness: "claude",
			table:    "[credential.anthropic.claude]\nenv = \"ANTHROPIC_API_KEY\"\n",
			env:      map[string]string{"ANTHROPIC_API_KEY": "sk-ant"},
			wantErr:  ErrAPIKey,
			wantText: "anthropic via claude: api key, no plan quota",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			file := filepath.Join(home, tc.fileName)
			if tc.fixture != "" {
				writeFixture(t, file, tc.fixture)
			}
			writeQuotaFile(t, home, tc.table)
			s := loadSettingsFor(t, home)
			getenv := func(name string) string { return tc.env[name] }

			creds, err := s.Lookup(tc.provider, tc.harness, nil, getenv, fixedNow())
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got %v, want %v", err, tc.wantErr)
				}
				if tc.wantHas != "" {
					if has := strings.ReplaceAll(tc.wantHas, "FILE", file); !strings.Contains(err.Error(), has) {
						t.Fatalf("got %q, want it to contain %q", err, has)
					}
				} else if got, want := err.Error(), strings.ReplaceAll(tc.wantText, "FILE", file); got != want {
					t.Fatalf("got %q, want %q", got, want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(creds) != 1 || creds[0].Token != tc.wantTok || creds[0].Account != tc.harness {
				t.Fatalf("got %+v, want token %q on account %s", creds, tc.wantTok, tc.harness)
			}
		})
	}
}

func TestLookupConfigDirsAndUnusable(t *testing.T) {
	home := t.TempDir()
	writeQuotaFile(t, home, "[credential.anthropic.claude]\nconfig_dirs = [\"~/.claude\", \"~/.claude-x\"]\n")
	s := loadSettingsFor(t, home)

	creds, err := s.Lookup("anthropic", "claude", nil, nil, fixedNow())
	if err != nil {
		t.Fatal(err)
	}
	wantDirs := []string{filepath.Join(home, ".claude"), filepath.Join(home, ".claude-x")}
	if len(creds) != 2 {
		t.Fatalf("got %d credentials, want 2", len(creds))
	}
	for i, want := range wantDirs {
		wantAccount := fmt.Sprintf("claude:%c", 'a'+i)
		if creds[i].Account != wantAccount || creds[i].ConfigDir != want || creds[i].Token != "" {
			t.Errorf("credential %d = %+v, want account %s in %s with no token", i, creds[i], wantAccount, want)
		}
	}

	unusable := []struct {
		name     string
		provider string
		harness  string
		body     string
		want     string
	}{
		{
			name:     "config_dirs for a provider that does not take one",
			provider: "kenari",
			harness:  "pi",
			body:     "[credential.kenari.pi]\nconfig_dirs = [\"~/x\"]\n",
			want:     "kenari via pi: [credential.kenari.pi] has no usable value: it takes file and token, key_file, env or config_dirs",
		},
		{
			name:     "empty table",
			provider: "openai",
			harness:  "pi",
			body:     "[credential.openai.pi]\n",
			want:     "openai via pi: [credential.openai.pi] has no usable value: it takes file and token, key_file, env or config_dirs",
		},
		{
			name:     "file without token",
			provider: "openai",
			harness:  "pi",
			body:     "[credential.openai.pi]\nfile = \"~/tok.json\"\n",
			want:     "openai via pi: [credential.openai.pi] has no usable value: it takes file and token, key_file, env or config_dirs",
		},
		{
			name:     "two kinds",
			provider: "openai",
			harness:  "pi",
			body:     "[credential.openai.pi]\nfile = \"~/tok.json\"\ntoken = \"openai.access\"\nenv = \"OPENAI_KEY\"\n",
			want:     "openai via pi: [credential.openai.pi] has no usable value: it takes file and token, key_file, env or config_dirs",
		},
	}
	for _, tc := range unusable {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			writeQuotaFile(t, home, tc.body)
			s := loadSettingsFor(t, home)
			_, err := s.Lookup(tc.provider, tc.harness, nil, nil, fixedNow())
			if !errors.Is(err, ErrNoKey) {
				t.Fatalf("got %v, want ErrNoKey", err)
			}
			if err.Error() != tc.want {
				t.Fatalf("got %q, want %q", err, tc.want)
			}
		})
	}
}

func TestLookupPiKeyForms(t *testing.T) {
	cases := []struct {
		name    string
		apiKey  string
		wantTok string
		wantErr string // the exact text, with FILE for the models.json path
	}{
		{name: "env name", apiKey: "$K1", wantTok: "v1"},
		{name: "braced env name", apiKey: "${K1}", wantTok: "v1"},
		{name: "literal", apiKey: "lit-key", wantTok: "lit-key"},
		{name: "escaped dollar", apiKey: "$$lit", wantTok: "$lit"},
		{name: "escaped bang", apiKey: "$!lit", wantTok: "!lit"},
		{
			name:    "a command",
			apiKey:  "!cmd",
			wantErr: "kenari via pi: providers.kenari.apiKey in FILE is a command; anjir2 does not run it: add [credential.kenari.pi] to ~/.anjir2/quota.toml",
		},
		{
			name:    "empty env",
			apiKey:  "$EMPTY",
			wantErr: "kenari via pi: env EMPTY named by providers.kenari.apiKey in FILE is empty",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			file := writePiModels(t, home, fmt.Sprintf(`{"providers":{"kenari":{"apiKey":%q}}}`, tc.apiKey))
			getenv := func(name string) string {
				if name == "K1" {
					return " v1 "
				}
				return ""
			}
			creds, err := (Settings{}).Lookup("kenari", "pi", DefaultSources(home), getenv, fixedNow())
			if tc.wantErr != "" {
				if !errors.Is(err, ErrNoKey) {
					t.Fatalf("got %v, want ErrNoKey", err)
				}
				if got, want := err.Error(), strings.ReplaceAll(tc.wantErr, "FILE", file); got != want {
					t.Fatalf("got %q, want %q", got, want)
				}
				for _, secret := range []string{"v1", "lit-key"} {
					if strings.Contains(strings.ReplaceAll(err.Error(), file, "FILE"), secret) {
						t.Fatalf("the error text holds %q: %v", secret, err)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(creds) != 1 || creds[0].Token != tc.wantTok || creds[0].Account != "pi" {
				t.Fatalf("got %+v, want token %q on account pi", creds, tc.wantTok)
			}
		})
	}
}

func TestLookupPiKeyNotInQuotaToml(t *testing.T) {
	// pi_key is not a key of the file: it warns and cannot turn the pi form on.
	home := t.TempDir()
	path := writeQuotaFile(t, home, "[credential.kenari.pi]\npi_key = true\n")
	_, warnings, err := LoadSettings(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `unknown key "pi_key" in [credential.kenari.pi]`) {
		t.Fatalf("warnings = %v, want one unknown key warning for pi_key", warnings)
	}
	if !strings.HasPrefix(warnings[0], path+":") {
		t.Fatalf("warning %q does not name %s", warnings[0], path)
	}

	// A [credential.<p>.pi] table from quota.toml still wins whole.
	home = t.TempDir()
	writePiModels(t, home, `{"providers":{"kenari":{"apiKey":"from-pi"}}}`)
	writeFixture(t, filepath.Join(home, "tok.json"), `{"kenari":{"apiKey":"from-table"}}`)
	writeQuotaFile(t, home, "[credential.kenari.pi]\nfile = \"~/tok.json\"\ntoken = \"kenari.apiKey\"\n")
	getenv := func(string) string { return "v1" }
	creds, err := loadSettingsFor(t, home).Lookup("kenari", "pi", DefaultSources(home), getenv, fixedNow())
	if err != nil {
		t.Fatal(err)
	}
	if len(creds) != 1 || creds[0].Token != "from-table" {
		t.Fatalf("got %+v, want the quota.toml token", creds)
	}

	// Without PiKey a $NAME value in the user's own file is a literal.
	home = t.TempDir()
	writeFixture(t, filepath.Join(home, "tok.json"), `{"kenari":{"apiKey":"$K1"}}`)
	writeQuotaFile(t, home, "[credential.kenari.pi]\nfile = \"~/tok.json\"\ntoken = \"kenari.apiKey\"\n")
	creds, err = loadSettingsFor(t, home).Lookup("kenari", "pi", nil, getenv, fixedNow())
	if err != nil {
		t.Fatal(err)
	}
	if len(creds) != 1 || creds[0].Token != "$K1" {
		t.Fatalf("got %+v, want the literal $K1", creds)
	}
}

// writePiAuth writes pi's auth.json under home and returns its path.
func writePiAuth(t *testing.T, home, doc string) string {
	t.Helper()
	path := filepath.Join(home, ".pi", "agent", "auth.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	return writeFixture(t, path, doc)
}

// writeCodexAuth writes the Codex CLI's auth.json under home and returns its
// path.
func writeCodexAuth(t *testing.T, home, doc string) string {
	t.Helper()
	path := filepath.Join(home, ".codex", "auth.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	return writeFixture(t, path, doc)
}

// noSecret reports whether text holds any of the fake secrets below. The
// error texts of every lookup keep the login out of them.
func noSecret(text string, secrets ...string) bool {
	for _, s := range secrets {
		if strings.Contains(text, s) {
			return false
		}
	}
	return true
}

func TestLookupPiAuthType(t *testing.T) {
	now := fixedNow()
	const secret = "p-test"
	cases := []struct {
		name     string
		doc      string
		wantErr  error
		wantText string // the exact text, with FILE for the auth.json path
		wantTok  string
	}{
		{
			name:    "oauth with a future expiry",
			doc:     fmt.Sprintf(`{"openai":{"type":"oauth","access":%q,"expires":%d}}`, secret, now.Add(time.Hour).UnixMilli()),
			wantTok: secret,
		},
		{
			name:     "an api key",
			doc:      `{"openai":{"type":"api_key","key":"sk-test"}}`,
			wantErr:  ErrAPIKey,
			wantText: "openai via pi: api key, no plan quota",
		},
		{
			name:     "another kind",
			doc:      `{"openai":{"type":"device","access":"` + secret + `"}}`,
			wantErr:  ErrNoKey,
			wantText: "openai via pi: openai.type in FILE is not oauth",
		},
		{
			name:    "no type",
			doc:     `{"openai":{"access":"` + secret + `"}}`,
			wantTok: secret,
		},
		{
			name:     "no entry",
			doc:      `{}`,
			wantErr:  ErrNoKey,
			wantText: "openai via pi: no token at openai.access in FILE",
		},
		{
			name:     "expired",
			doc:      fmt.Sprintf(`{"openai":{"type":"oauth","access":%q,"expires":%d}}`, secret, now.Add(-time.Hour).UnixMilli()),
			wantErr:  ErrLoginExpired,
			wantText: "openai via pi: login expired; run pi once",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			file := writePiAuth(t, home, tc.doc)
			creds, err := (Settings{}).Lookup("openai", "pi", DefaultSources(home), nil, now)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got %v, want %v", err, tc.wantErr)
				}
				if got, want := err.Error(), strings.ReplaceAll(tc.wantText, "FILE", file); got != want {
					t.Fatalf("got %q, want %q", got, want)
				}
				if !noSecret(err.Error(), secret) {
					t.Fatalf("the error text holds the token: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(creds) != 1 || creds[0].Token != tc.wantTok || creds[0].Account != "pi" || creds[0].AccountID != "" {
				t.Fatalf("got %+v, want token %q on account pi with no account id", creds, tc.wantTok)
			}
		})
	}

	// No auth.json at all is a missing token too, and the text names the file.
	home := t.TempDir()
	_, err := (Settings{}).Lookup("openai", "pi", DefaultSources(home), nil, now)
	file := filepath.Join(home, ".pi", "agent", "auth.json")
	if !errors.Is(err, ErrNoKey) || !strings.Contains(err.Error(), file) {
		t.Fatalf("no file: got %v, want ErrNoKey naming %s", err, file)
	}
}

func TestLookupCodexAccountID(t *testing.T) {
	const secret, account = "c-test", "acct-test"
	cases := []struct {
		name    string
		doc     string
		wantErr error
		wantID  string
	}{
		{
			name:   "account id trimmed",
			doc:    `{"tokens":{"access_token":"c-test","account_id":" acct-test "}}`,
			wantID: account,
		},
		{
			name: "no account id",
			doc:  `{"tokens":{"access_token":"c-test"}}`,
		},
		{
			name: "a numeric account id",
			doc:  `{"tokens":{"access_token":"c-test","account_id":7}}`,
		},
		{
			name:    "no token",
			doc:     `{"tokens":{}}`,
			wantErr: ErrNoKey,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			file := writeCodexAuth(t, home, tc.doc)
			creds, err := (Settings{}).Lookup("openai", "codex", DefaultSources(home), nil, fixedNow())
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got %v, want %v", err, tc.wantErr)
				}
				want := "openai via codex: no token at tokens.access_token in " + file
				if err.Error() != want {
					t.Fatalf("got %q, want %q", err, want)
				}
				if !noSecret(err.Error(), secret, account) {
					t.Fatalf("the error text holds a value: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(creds) != 1 || creds[0].Token != secret || creds[0].AccountID != tc.wantID || creds[0].Account != "codex" {
				t.Fatalf("got %+v, want token %q with account id %q on account codex", creds, secret, tc.wantID)
			}
		})
	}
}

func TestLookupOpenAINoCrossHarness(t *testing.T) {
	// Only the Codex CLI's login: a pi lane is unreadable and never takes it.
	home := t.TempDir()
	codexFile := writeCodexAuth(t, home, `{"tokens":{"access_token":"c-test","account_id":"acct-test"}}`)
	piFile := filepath.Join(home, ".pi", "agent", "auth.json")
	creds, err := (Settings{}).Lookup("openai", "pi", DefaultSources(home), nil, fixedNow())
	if !errors.Is(err, ErrNoKey) {
		t.Fatalf("pi: got %v, want ErrNoKey", err)
	}
	if !strings.Contains(err.Error(), piFile) || strings.Contains(err.Error(), codexFile) {
		t.Fatalf("pi: %v, want it to name %s only", err, piFile)
	}
	for _, c := range creds {
		if !noSecret(c.Token+c.AccountID, "c-test", "acct-test") {
			t.Fatalf("pi: got the codex login: %+v", c)
		}
	}

	// Only pi's login: a codex lane is unreadable and never takes it.
	home = t.TempDir()
	piFile = writePiAuth(t, home, `{"openai":{"type":"oauth","access":"p-test","expires":1795000000000}}`)
	codexFile = filepath.Join(home, ".codex", "auth.json")
	creds, err = (Settings{}).Lookup("openai", "codex", DefaultSources(home), nil, fixedNow())
	if !errors.Is(err, ErrNoKey) {
		t.Fatalf("codex: got %v, want ErrNoKey", err)
	}
	if !strings.Contains(err.Error(), codexFile) || strings.Contains(err.Error(), piFile) {
		t.Fatalf("codex: %v, want it to name %s only", err, codexFile)
	}
	for _, c := range creds {
		if !noSecret(c.Token+c.AccountID, "p-test") {
			t.Fatalf("codex: got the pi login: %+v", c)
		}
	}

	// A harness with no source at all is named in the missing-table text.
	_, err = (Settings{}).Lookup("openai", "opencode", DefaultSources(home), nil, fixedNow())
	if !errors.Is(err, ErrNoKey) || !strings.Contains(err.Error(), "[credential.openai.opencode]") {
		t.Fatalf("opencode: got %v, want ErrNoKey naming [credential.openai.opencode]", err)
	}
}

func TestLookupSourceFieldsFromQuotaToml(t *testing.T) {
	home := t.TempDir()
	writeQuotaFile(t, home, "[credential.openai.pi]\nfile = \"~/b.json\"\ntoken = \"tokens.access_token\"\naccount_id = \"tokens.account_id\"\n")
	writeFixture(t, filepath.Join(home, "b.json"), `{"tokens":{"access_token":"b-test","account_id":" acct-b "}}`)
	// Both built-in logins hold another token: the table reads neither.
	writePiAuth(t, home, piAuthDoc)
	writeCodexAuth(t, home, codexAuthDoc)

	s, warnings, err := LoadSettings(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}
	creds, err := s.Lookup("openai", "pi", DefaultSources(home), nil, fixedNow())
	if err != nil {
		t.Fatal(err)
	}
	if len(creds) != 1 || creds[0].Token != "b-test" || creds[0].AccountID != "acct-b" || creds[0].Account != "pi" {
		t.Fatalf("got %+v, want the table's token with the trimmed account id on account pi", creds)
	}
	if !noSecret(creds[0].Token+creds[0].AccountID, "p-test", "c-test", "acct-test") {
		t.Fatalf("got the built-in login instead of the table: %+v", creds)
	}

	// The old key names are unknown keys, and still read no account id.
	home = t.TempDir()
	path := writeQuotaFile(t, home, "[credential.openai.codex]\nfile = \"~/tok.json\"\ntoken = \"tokens.access_token\"\ntype_at = \"tokens.type\"\naccount_id_at = \"tokens.account_id\"\n")
	s, warnings, err = LoadSettings(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 2 {
		t.Fatalf("warnings = %v, want two unknown key warnings", warnings)
	}
	for _, key := range []string{"account_id_at", "type_at"} {
		if !strings.Contains(warnings[0]+warnings[1], `unknown key "`+key+`" in [credential.openai.codex]`) {
			t.Fatalf("warnings = %v, want one for %s", warnings, key)
		}
	}
	for _, w := range warnings {
		if !strings.HasPrefix(w, path+":") {
			t.Fatalf("warning %q does not name %s", w, path)
		}
	}

	writeFixture(t, filepath.Join(home, "tok.json"), `{"tokens":{"access_token":"from-table","account_id":"acct-test"}}`)
	writeCodexAuth(t, home, `{"tokens":{"access_token":"from-codex","account_id":"acct-test"}}`)
	creds, err = s.Lookup("openai", "codex", DefaultSources(home), nil, fixedNow())
	if err != nil {
		t.Fatal(err)
	}
	if len(creds) != 1 || creds[0].Token != "from-table" || creds[0].AccountID != "" {
		t.Fatalf("got %+v, want the table's token and no account id", creds)
	}
}

func TestLookupTableTypePath(t *testing.T) {
	const secret, kind = "b-test", "bearer"
	cases := []struct {
		name     string
		doc      string
		wantErr  error
		wantText string // the exact text, with FILE for b.json's path
	}{
		{name: "oauth", doc: `{"openai":{"type":"oauth","access":"` + secret + `"}}`},
		{name: "no type", doc: `{"openai":{"access":"` + secret + `"}}`},
		{
			name:     "an api key",
			doc:      `{"openai":{"type":"api_key","access":"` + secret + `"}}`,
			wantErr:  ErrAPIKey,
			wantText: "openai via pi: api key, no plan quota",
		},
		{
			name:     "another kind",
			doc:      `{"openai":{"type":"` + kind + `","access":"` + secret + `"}}`,
			wantErr:  ErrNoKey,
			wantText: "openai via pi: openai.type in FILE is not oauth",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			file := writeFixture(t, filepath.Join(home, "b.json"), tc.doc)
			writeQuotaFile(t, home, "[credential.openai.pi]\nfile = \"~/b.json\"\ntoken = \"openai.access\"\ntype = \"openai.type\"\n")
			s := loadSettingsFor(t, home)
			creds, err := s.Lookup("openai", "pi", DefaultSources(home), nil, fixedNow())
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("got %v, want %v", err, tc.wantErr)
				}
				if got, want := err.Error(), strings.ReplaceAll(tc.wantText, "FILE", file); got != want {
					t.Fatalf("got %q, want %q", got, want)
				}
				if !noSecret(err.Error(), secret, kind) {
					t.Fatalf("the error text holds a value: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(creds) != 1 || creds[0].Token != secret || creds[0].AccountID != "" || creds[0].Account != "pi" {
				t.Fatalf("got %+v, want token %q on account pi", creds, secret)
			}
		})
	}
}

func TestLookupTableFieldsNeedFile(t *testing.T) {
	const want = "openai via pi: [credential.openai.pi] takes type and account_id only with file and token"
	cases := []struct{ name, table string }{
		{"account_id with env", "env = \"B_KEY\"\naccount_id = \"tokens.account_id\"\n"},
		{"type with key_file", "key_file = \"~/b.key\"\ntype = \"openai.type\"\n"},
		{"account_id without token", "file = \"~/b.json\"\naccount_id = \"tokens.account_id\"\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			writeQuotaFile(t, home, "[credential.openai.pi]\n"+tc.table)
			s := loadSettingsFor(t, home)
			creds, err := s.Lookup("openai", "pi", DefaultSources(home), nil, fixedNow())
			if !errors.Is(err, ErrNoKey) {
				t.Fatalf("got %v (%+v), want ErrNoKey", err, creds)
			}
			if err.Error() != want {
				t.Fatalf("got %q, want %q", err.Error(), want)
			}
			if !noSecret(err.Error(), "b-test", "acct-b", "B_KEY") {
				t.Fatalf("the error text holds a value: %v", err)
			}
		})
	}
}
