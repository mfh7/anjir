package quota

import (
	"context"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestLoadSettingsAccountTables: [account.<provider>.<name>] tables are read
// with their paths expanded; a table of an unknown provider or of a command
// provider is left out with a warning, so is a table with more than one
// config dir, and an unknown key warns as in a credential table.
func TestLoadSettingsAccountTables(t *testing.T) {
	home := t.TempDir()
	path := writeQuotaFile(t, home, `[account.openai.A]
file = "~/.codex/auth.json"
token = "tokens.access_token"
account_id = "tokens.account_id"

[account.openai.B]
file = "~/.codex-b/auth.json"
token = "tokens.access_token"
tokn = "x"

[account.openai.D]
config_dirs = ["~/d1", "~/d2"]

[account.nope.X]
file = "~/x.json"
token = "t"

[provider.local]
lane = "local"
cmd = "/bin/true"

[account.local.Y]
file = "~/y.json"
token = "t"
`)
	s, warnings, err := LoadSettings(home)
	if err != nil {
		t.Fatal(err)
	}
	a := s.Accounts["openai"]["A"]
	if a.File != filepath.Join(home, ".codex", "auth.json") || a.Token != "tokens.access_token" || a.AccountIDAt != "tokens.account_id" {
		t.Fatalf("account A = %+v, want the table with ~ expanded", a)
	}
	if _, ok := s.Accounts["openai"]["B"]; !ok {
		t.Fatalf("accounts = %+v, want B kept despite its unknown key", s.Accounts)
	}
	if _, ok := s.Accounts["nope"]; ok {
		t.Fatalf("accounts = %+v, want the unknown provider left out", s.Accounts)
	}
	if _, ok := s.Accounts["openai"]["D"]; ok {
		t.Fatalf("accounts = %+v, want D left out: two config dirs are two logins", s.Accounts)
	}
	if _, ok := s.Accounts["local"]; ok {
		t.Fatalf("accounts = %+v, want the command provider's table left out", s.Accounts)
	}
	want := []string{
		path + `: [account.local.*] left out: provider "local" reads its quota from a command, not a login`,
		path + `: [account.nope.*] left out: no provider "nope"`,
		path + `: [account.openai.D] left out: an account is one login, config_dirs names 2`,
		path + `: unknown key "tokn" in [account.openai.B]: it takes file, token, expires, type, account_id, key_file, env or config_dirs`,
	}
	slices.Sort(want)
	if !slices.Equal(warnings, want) {
		t.Fatalf("warnings = %q, want %q", warnings, want)
	}
}

// TestMachineAccountRows: a provider with account tables prints one set of
// rows per account, sorted by name and named by it, each read with its own
// login; the harness rows are not printed; an account whose login is missing
// prints its failed row and is never left out.
func TestMachineAccountRows(t *testing.T) {
	ctx := context.Background()
	home := openAIHome(t)
	writeFixture(t, filepath.Join(home, "a.json"), `{"tokens":{"access_token":"a-test","account_id":"acct-a"}}`)
	writeFixture(t, filepath.Join(home, "b.json"), `{"tokens":{"access_token":"b-test","account_id":"acct-b"}}`)
	writeQuotaFile(t, home, `[account.openai.B]
file = "~/b.json"
token = "tokens.access_token"
account_id = "tokens.account_id"

[account.openai.A]
file = "~/a.json"
token = "tokens.access_token"
account_id = "tokens.account_id"

[account.openai.C]
file = "~/missing.json"
token = "tokens.access_token"
`)
	s := loadSettingsFor(t, home)
	srv := newOpenAIServer(t, http.StatusOK, openAIBody)
	b := NewBuiltin(home, s)
	b.Now = func() time.Time { return testNow }
	b.Fetchers = map[string]Fetcher{"openai": OpenAIFetcher(srv.srv.Client(), srv.srv.URL, "")}

	var got []string
	for _, l := range b.Machine(ctx) {
		if l.Lane != "openai" || (l.Window != "5h" && l.State != "unknown") {
			continue
		}
		l.ReadAt = time.Time{}
		got = append(got, l.String())
	}
	want := []string{
		"lane=openai account=A window=5h used_pct=40.0 resets=2026-12-01T00:00:00Z read_at=- source=api state=ok",
		"lane=openai account=B window=5h used_pct=40.0 resets=2026-12-01T00:00:00Z read_at=- source=api state=ok",
		"lane=openai account=C window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=no-key",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("rows =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	var sent []string
	for _, c := range srv.seen() {
		sent = append(sent, c.auth+" "+strings.Join(c.acct, ","))
	}
	if want := []string{"Bearer a-test acct-a", "Bearer b-test acct-b"}; !slices.Equal(sent, want) {
		t.Fatalf("server saw %q, want %q: each account's own login, no harness login", sent, want)
	}
}

// TestMachineAccountNamedCodexNoRollout: an account named codex whose login is
// refused shows its failed row; it never takes the Codex CLI's rollout, which
// belongs to the codex harness and may be another subscription's.
func TestMachineAccountNamedCodexNoRollout(t *testing.T) {
	ctx := context.Background()
	home := openAIHome(t)
	writeFixture(t, filepath.Join(home, "c.json"), `{"tokens":{"access_token":"c-test","account_id":"acct-c"}}`)
	writeQuotaFile(t, home, `[account.openai.codex]
file = "~/c.json"
token = "tokens.access_token"
account_id = "tokens.account_id"
`)
	sessions := t.TempDir()
	writeRollout(t, sessions, "rollout-1.jsonl", rolloutLine, time.Date(2026, 11, 22, 3, 30, 0, 0, time.UTC))
	srv := newOpenAIServer(t, http.StatusUnauthorized, "")
	b := NewBuiltin(home, loadSettingsFor(t, home))
	b.Now = func() time.Time { return testNow }
	b.Fetchers = map[string]Fetcher{"openai": OpenAIFetcher(srv.srv.Client(), srv.srv.URL, sessions)}

	var got []string
	for _, l := range b.Machine(ctx) {
		if l.Lane == "openai" {
			l.ReadAt = time.Time{}
			got = append(got, l.String())
		}
	}
	want := []string{"lane=openai account=codex window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=\"HTTP 401\""}
	if !slices.Equal(got, want) {
		t.Fatalf("rows =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestMachineAccountRowsDistinctLogins: two named accounts whose resolved
// account text would coincide ("A" from a config dir names A:a) still read
// with their own login. The fetch memo keys on the table's name, so one
// account never shows the other's quota.
func TestMachineAccountRowsDistinctLogins(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	writeFixture(t, filepath.Join(home, "a.json"), `{"tokens":{"access_token":"a-test"}}`)
	writeQuotaFile(t, home, `[account.anthropic.A]
config_dirs = ["~/profile"]

[account.anthropic."A:a"]
file = "~/a.json"
token = "tokens.access_token"
`)
	b := NewBuiltin(home, loadSettingsFor(t, home))
	b.Now = func() time.Time { return testNow }
	var sent []string
	b.Fetchers = map[string]Fetcher{"anthropic": func(_ context.Context, c Credential) ([]Line, error) {
		sent = append(sent, c.Account)
		used := 20.0
		if c.ConfigDir != "" {
			used = 10
		}
		return []Line{{
			Lane: "anthropic", Account: c.Account, Window: "5h", UsedPct: used,
			HasUsedPct: true, Resets: testNow.Add(time.Hour), Source: "api",
		}}, nil
	}}

	var got []string
	for _, l := range b.Machine(ctx) {
		if l.Lane == "anthropic" {
			got = append(got, l.String())
		}
	}
	want := []string{
		"lane=anthropic account=A window=5h used_pct=10.0 resets=2026-11-22T05:00:00Z read_at=- source=api state=ok",
		"lane=anthropic account=A:a window=5h used_pct=20.0 resets=2026-11-22T05:00:00Z read_at=- source=api state=ok",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("rows =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if want := []string{"A", "A:a"}; !slices.Equal(sent, want) {
		t.Fatalf("fetches saw %q, want %q: one read per account under its own name", sent, want)
	}
}
