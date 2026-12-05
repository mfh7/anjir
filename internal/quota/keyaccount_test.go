package quota

import (
	"context"
	"strings"
	"testing"
	"time"
)

// keyBuiltin is a Builtin whose kenari and zai pairs are the given quota.toml
// tables, read by a fake fetcher that answers with the credential's account.
func keyBuiltin(tables map[string]map[string]CredentialSource, env map[string]string) *Builtin {
	fetch := func(_ context.Context, c Credential) ([]Line, error) {
		return []Line{{Lane: "kenari", Account: c.Account, Window: "1mo", UsedPct: 7.8, HasUsedPct: true, Source: "api"}}, nil
	}
	return &Builtin{
		Settings: Settings{Credentials: tables},
		Fetchers: map[string]Fetcher{"kenari": fetch, "zai": fetch},
		Getenv:   func(name string) string { return env[name] },
		Now:      func() time.Time { return testNow },
	}
}

// machineLines returns the machine lines of lane.
func machineLines(b *Builtin, lane string) []string {
	var out []string
	for _, l := range b.Machine(context.Background()) {
		if l.Lane == lane {
			out = append(out, l.String())
		}
	}
	return out
}

// TestMachineKeyHasNoAccount: a provider whose key pairs come to one key prints
// its rows, read or failed, with account=- (D-1998); a pair that is no key
// keeps its harness.
func TestMachineKeyHasNoAccount(t *testing.T) {
	b := keyBuiltin(map[string]map[string]CredentialSource{
		"kenari": {"pi": {Env: "KENARI_PI"}, "opencode": {}},
		"zai":    {"pi": {Env: "ZAI_PI"}},
	}, map[string]string{"KENARI_PI": "k1"})
	got := append(machineLines(b, "kenari"), machineLines(b, "zai")...)
	want := []string{
		"lane=kenari account=opencode window=5h",
		"lane=kenari account=- window=1mo used_pct=7.8",
		"lane=zai account=- window=5h used=- limit=-",
	}
	if len(got) != len(want) {
		t.Fatalf("lines = %q, want %d", got, len(want))
	}
	for i := range want {
		if !strings.HasPrefix(got[i], want[i]) {
			t.Errorf("line %d = %q, want prefix %q", i, got[i], want[i])
		}
	}
	if !strings.HasSuffix(got[2], "reason=no-key") {
		t.Errorf("zai line = %q, want reason=no-key", got[2])
	}
}

// TestMachineKeysAccounts: one key read through two harnesses is one row with
// no account; two distinct keys, or a key beside a failed key pair, keep their
// harness accounts.
func TestMachineKeysAccounts(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"same key", map[string]string{"A": "k", "B": "k"}, []string{"account=-"}},
		{"two keys", map[string]string{"A": "k1", "B": "k2"}, []string{"account=opencode", "account=pi"}},
		{"one failed", map[string]string{"A": "k1"}, []string{"account=opencode", "account=pi"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := keyBuiltin(map[string]map[string]CredentialSource{
				"kenari": {"opencode": {Env: "B"}, "pi": {Env: "A"}},
			}, tc.env)
			got := machineLines(b, "kenari")
			if len(got) != len(tc.want) {
				t.Fatalf("lines = %q, want %d", got, len(tc.want))
			}
			for i, w := range tc.want {
				if !strings.HasPrefix(got[i], "lane=kenari "+w+" ") {
					t.Errorf("line %d = %q, want %s", i, got[i], w)
				}
			}
		})
	}
}
