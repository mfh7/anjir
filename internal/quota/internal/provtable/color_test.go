package provtable

import (
	"slices"
	"strings"
	"testing"
)

// TestColor: the built-in providers carry the mockup's colours; Validate
// takes "#rrggbb" only, on a command provider too; Load keeps a table whose
// colour is wrong or written empty, without the colour and with one warning,
// and warns about no table without the key.
func TestColor(t *testing.T) {
	ps, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]Color{"anthropic": "#e8866e", "openai": "#4cc79f", "kenari": "#f2776f", "zai": "#6f9dff"} {
		if ps[name].Color != want {
			t.Errorf("built-in %s colour = %q, want %q", name, ps[name].Color, want)
		}
	}

	cmd := Provider{Lane: "acme", Cmd: "/bin/q", Color: "#A1b2C3"}
	if err := Validate(cmd); err != nil {
		t.Errorf("Validate(%q) = %v, want nil", cmd.Color, err)
	}
	for _, bad := range []Color{"orange", "#12", "#1234567", "a1b2c3d", "#gggggg"} {
		cmd.Color = bad
		if err := Validate(cmd); err == nil || err.Error() != `color "`+string(bad)+`": want #rrggbb` {
			t.Errorf("Validate(%q) = %v, want a colour error", bad, err)
		}
	}

	path := writeQuota(t, "[provider.acme]\nlane = \"acme\"\ncmd = \"/bin/q\"\ncolor = \"orange\"\n\n"+
		"[provider.arr]\nlane = \"arr\"\ncmd = \"/bin/q\"\ncolor = [\"#000000\"]\n\n"+
		"[provider.blank]\nlane = \"blank\"\ncmd = \"/bin/q\"\ncolor = \"\"\n\n"+
		"[provider.none]\nlane = \"none\"\ncmd = \"/bin/q\"\n\n"+
		"[provider.ok]\nlane = \"ok\"\ncmd = \"/bin/q\"\ncolor = \"#00ff00\"\n")
	out, warnings, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		path + `: [provider.acme] color "orange" left out: want #rrggbb`,
		path + `: [provider.arr] color "[#000000]" left out: want #rrggbb`,
		path + `: [provider.blank] color "" left out: want #rrggbb`,
	}
	if !slices.Equal(warnings, want) {
		t.Errorf("warnings = %q, want %q", warnings, want)
	}
	for name, colour := range map[string]Color{"acme": "", "arr": "", "blank": "", "none": "", "ok": "#00ff00"} {
		if p, kept := out[name]; !kept || p.Color != colour || p.Cmd != "/bin/q" {
			t.Errorf("provider %s = %+v (kept %v), want cmd /bin/q and colour %q", name, p, kept, colour)
		}
	}
	for _, w := range warnings {
		if strings.Contains(w, "unknown key") {
			t.Errorf("colour read as an unknown key: %q", w)
		}
	}
}
