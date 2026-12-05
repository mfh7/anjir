package quota

import (
	"context"
	"maps"
	"testing"
	"time"
)

// TestMachineColor: every machine line, read or failed, carries its
// provider's colour: the built-in one, a user table's, or none after a wrong
// colour; the machine form prints no colour.
func TestMachineColor(t *testing.T) {
	home := t.TempDir()
	writeQuotaFile(t, home, "[provider.acme]\nlane = \"acme\"\ncmd = \"/bin/q\"\ncolor = \"#123456\"\n\n"+
		"[provider.bad]\nlane = \"bad\"\ncmd = \"/bin/q\"\ncolor = 5\n")
	s, warnings, err := LoadSettings(home)
	if err != nil {
		t.Fatal(err)
	}
	if want := SettingsPath(home) + `: [provider.bad] color "5" left out: want #rrggbb`; len(warnings) != 1 || warnings[0] != want {
		t.Errorf("warnings = %q, want [%q]", warnings, want)
	}
	read := func(_ context.Context, c Credential) ([]Line, error) {
		return []Line{{Lane: c.Provider, Account: c.Account, Window: "5h", UsedPct: 25, HasUsedPct: true, Source: "cmd"}}, nil
	}
	b := &Builtin{Settings: s, Providers: s.Providers, Fetchers: map[string]Fetcher{"acme": read, "bad": read},
		Now: func() time.Time { return testNow }}
	got := map[string]string{}
	for _, l := range b.Machine(context.Background()) {
		got[l.Lane] = l.Color
		plain := l
		plain.Color = ""
		if l.String() != plain.String() {
			t.Errorf("machine line with colour = %q, want %q", l.String(), plain.String())
		}
	}
	want := map[string]string{"claude": "#e8866e", "openai": "#4cc79f", "kenari": "#f2776f", "zai": "#6f9dff", "acme": "#123456", "bad": ""}
	if !maps.Equal(got, want) {
		t.Errorf("colours by lane = %v, want %v", got, want)
	}
}
