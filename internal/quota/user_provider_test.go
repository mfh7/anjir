package quota

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// acmeQuota is a quota.toml that adds the provider acme, with its credential.
const acmeQuota = `[credential.acme.pi]
env = "ACME_KEY"

[provider.acme]
lane = "acme"
url = "https://acme.example/usage"
headers = { X-Key = "{token}" }
keys = ""
used_pct = "pct"
`

// TestLoadSettingsReadsProviderTables: a [provider.<name>] table of quota.toml
// is read into Settings.Providers over the embedded ones, with no unknown key
// warning; a bad one is left out with provtable's warning only.
func TestLoadSettingsReadsProviderTables(t *testing.T) {
	home := t.TempDir()
	writeQuotaFile(t, home, acmeQuota)
	s := loadSettingsFor(t, home)
	if got := slices.Sorted(maps.Keys(s.Providers)); !slices.Equal(got, []string{"acme", "anthropic", "kenari", "openai", "zai"}) {
		t.Fatalf("providers = %v, want acme and the four built-in ones", got)
	}
	if a := s.Providers["acme"]; a.Lane != "acme" || a.URL != "https://acme.example/usage" {
		t.Errorf("acme = %+v", a)
	}

	path := writeQuotaFile(t, home, acmeQuota+"\n[provider.kenari]\nlane = \"kenari2\"\nurl = \"https://k.example/u\"\nkeys = \"\"\nused_pct = \"p\"\n")
	s, warnings, err := LoadSettings(home)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{path + `: [provider.kenari] left out: lane "kenari2": the built-in provider kenari keeps its lane "kenari"`}
	if !slices.Equal(warnings, want) {
		t.Errorf("warnings = %q, want %q", warnings, want)
	}
	if s.Providers["kenari"].Lane != "kenari" || s.Providers["acme"].Lane != "acme" {
		t.Errorf("providers = %+v, want the built-in kenari kept and acme added", s.Providers)
	}
}

// TestNewBuiltinReadsUserProvider: a provider added in quota.toml is read with
// its credential, by a lane of its model and on its machine lane after v1's
// four.
func TestNewBuiltinReadsUserProvider(t *testing.T) {
	rt := &recordTransport{bodies: map[string]string{"acme.example": `{"5h":{"pct":12}}`}}
	saved := http.DefaultTransport
	http.DefaultTransport = rt
	t.Cleanup(func() { http.DefaultTransport = saved })
	home := t.TempDir()
	writeQuotaFile(t, home, acmeQuota)
	b := NewBuiltin(home, loadSettingsFor(t, home))
	b.Getenv = func(k string) string { return map[string]string{"ACME_KEY": "a-key"}[k] }

	r, checked, err := b.Read(context.Background(), config.Lane{Harness: "pi", Model: "acme/m1"})
	if err != nil || !checked {
		t.Fatalf("Read: %+v %v %v", r, checked, err)
	}
	var lanes []string
	var acme []string
	for _, l := range b.Machine(context.Background()) {
		if !slices.Contains(lanes, l.Lane) {
			lanes = append(lanes, l.Lane)
		}
		if l.Lane == "acme" {
			acme = append(acme, fmt.Sprintf("%s %s %g %s", l.Account, l.Window, l.UsedPct, l.Source))
		}
	}
	if want := []string{"claude", "chatgpt", "kenari", "zai", "acme"}; !slices.Equal(lanes, want) {
		t.Errorf("lanes = %v, want %v", lanes, want)
	}
	if want := []string{"pi 5h 12 api"}; !slices.Equal(acme, want) {
		t.Errorf("acme lines = %q, want %q", acme, want)
	}
	// One request for both reads (the fetch memo); X-Key is not recorded.
	if want := []string{"https://acme.example/usage "}; !slices.Equal(rt.seen, want) {
		t.Errorf("requests = %q, want %q", rt.seen, want)
	}
}
