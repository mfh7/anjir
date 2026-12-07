package provtable

import (
	"slices"
	"strings"
	"testing"
)

// TestDisplay: a provider table's display name is kept when it is 1 to 40
// printable characters, on a command provider too; any other value, "" and a
// blank one included, is left out with one warning and the table still reads.
// The rule holds for every spelling of the key: the decode folds DISPLAY and
// Display into the same field.
func TestDisplay(t *testing.T) {
	long := strings.Repeat("Q", maxDisplay+1)
	path := writeQuota(t, "[provider.qwen]\nlane = \"qwen\"\ncmd = \"/bin/q\"\ncolor = \"#082dff\"\ndisplay = \"Qwen\"\n\n"+
		"[provider.blank]\nlane = \"blank\"\ncmd = \"/bin/q\"\ndisplay = \"  \"\n\n"+
		"[provider.esc]\nlane = \"esc\"\ncmd = \"/bin/q\"\ndisplay = \"Q\\u001b[31m\"\n\n"+
		"[provider.long]\nlane = \"long\"\ncmd = \"/bin/q\"\ndisplay = \""+long+"\"\n\n"+
		"[provider.num]\nlane = \"num\"\ncmd = \"/bin/q\"\ndisplay = 7\n\n"+
		"[provider.numper]\nlane = \"numper\"\ncmd = \"/bin/q\"\nDISPLAY = 7\n\n"+
		"[provider.numtitle]\nlane = \"numtitle\"\ncmd = \"/bin/q\"\nDisplay = 7\n\n"+
		"[provider.blankper]\nlane = \"blankper\"\ncmd = \"/bin/q\"\nDISPLAY = \" \"\n\n"+
		"[provider.escper]\nlane = \"escper\"\ncmd = \"/bin/q\"\nDISPLAY = \"Q\\u001b[31m\"\n\n"+
		"[provider.longper]\nlane = \"longper\"\ncmd = \"/bin/q\"\nDISPLAY = \""+long+"\"\n\n"+
		"[provider.mixed]\nlane = \"mixed\"\ncmd = \"/bin/q\"\ndIsPlAy = \"Mixed\"\n")
	out, warnings, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	leftOut := ` left out: want 1 to 40 printable characters`
	want := []string{
		path + `: [provider.blank] display "  "` + leftOut,
		path + `: [provider.blankper] display " "` + leftOut,
		path + `: [provider.esc] display "Q\x1b[31m"` + leftOut,
		path + `: [provider.escper] display "Q\x1b[31m"` + leftOut,
		path + `: [provider.long] display "` + long + `"` + leftOut,
		path + `: [provider.longper] display "` + long + `"` + leftOut,
		path + `: [provider.num] display "7"` + leftOut,
		path + `: [provider.numper] display "7"` + leftOut,
		path + `: [provider.numtitle] display "7"` + leftOut,
	}
	if !slices.Equal(warnings, want) {
		t.Errorf("warnings = %q, want %q", warnings, want)
	}
	kept := map[string]Display{"qwen": "Qwen", "mixed": "Mixed", "blank": "", "blankper": "", "esc": "", "escper": "",
		"long": "", "longper": "", "num": "", "numper": "", "numtitle": ""}
	for name, display := range kept {
		if p, ok := out[name]; !ok || p.Display != display || p.Cmd != "/bin/q" {
			t.Errorf("provider %s = %+v (kept %v), want cmd /bin/q and display %q", name, p, ok, display)
		}
	}
	if out["qwen"].Color != "#082dff" {
		t.Errorf("qwen colour = %q, want #082dff", out["qwen"].Color)
	}

	if err := Validate(Provider{Lane: "qwen", Cmd: "/bin/q", Display: "Qwen"}); err != nil {
		t.Errorf("Validate(command provider with display) = %v, want nil", err)
	}
	if err := Validate(Provider{Lane: "qwen", Cmd: "/bin/q", Display: "Q\x1b"}); err == nil ||
		err.Error() != `display "Q\x1b": want 1 to 40 printable characters` {
		t.Errorf("Validate(bad display) = %v, want a display error", err)
	}
	ps, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	for name, p := range ps {
		if p.Display != "" {
			t.Errorf("built-in %s display = %q, want none (the dashboard's names hold them)", name, p.Display)
		}
	}
}
