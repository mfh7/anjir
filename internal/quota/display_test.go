package quota

import (
	"context"
	"testing"
	"time"
)

// TestMachineDisplay: every machine line of a provider whose table sets a
// display name carries it, a line of a provider without one carries none, and
// the machine form prints no display name.
func TestMachineDisplay(t *testing.T) {
	home := t.TempDir()
	writeQuotaFile(t, home, "[provider.qwen]\nlane = \"qwen\"\ncmd = \"/bin/q\"\ndisplay = \"Qwen\"\n\n"+
		"[provider.acme]\nlane = \"acme\"\ncmd = \"/bin/q\"\n")
	s, warnings, err := LoadSettings(home)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("LoadSettings = %q, %v", warnings, err)
	}
	read := func(_ context.Context, c Credential) ([]Line, error) {
		return []Line{{Lane: c.Provider, Account: c.Account, Window: "5h", UsedPct: 25, HasUsedPct: true, Source: "cmd"}}, nil
	}
	b := &Builtin{Settings: s, Providers: s.Providers, Fetchers: map[string]Fetcher{"qwen": read, "acme": read},
		Now: func() time.Time { return testNow }}
	got := map[string]string{}
	for _, l := range b.Machine(context.Background()) {
		got[l.Lane] = l.Display
		plain := l
		plain.Display = ""
		if l.String() != plain.String() {
			t.Errorf("machine line with display = %q, want %q", l.String(), plain.String())
		}
	}
	want := map[string]string{"qwen": "Qwen", "acme": ""}
	for lane, display := range want {
		if gotDisplay, ok := got[lane]; !ok || gotDisplay != display {
			t.Errorf("display of %s = %q (line present %v), want %q", lane, gotDisplay, ok, display)
		}
	}
}
