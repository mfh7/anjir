package assets

import (
	"slices"
	"strings"
	"testing"
)

// miniData is a literal copy of the tables parseData requires, with one seat.
const miniData = `
[roles]
writer = "w"
reviewer = "r"
spec = "s"
plan = "p"
manager = "m"
architect = "a"

[seat_defaults]
tier = "one-shot"
models = []

[seat_defaults.write]
text_rule = "WRITE"

[seat_defaults.review]
text_rule = "REVIEW"

[seats.w]
position = "W"
duties = "d"
`

// TestBuiltinDataHoldsRolesAndDefaults: the embedded file has all six roles and
// every key of [seat_defaults].
func TestBuiltinDataHoldsRolesAndDefaults(t *testing.T) {
	isolateHome(t)
	d, err := BuiltinData()
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range RoleNames() {
		if d.Roles.Lookup(role) == "" {
			t.Errorf("role %s has no seat", role)
		}
	}
	if d.Defaults.Tier != "one-shot" || len(d.Defaults.Models) != 0 {
		t.Errorf("defaults = %+v, want tier one-shot and no models", d.Defaults)
	}
	if d.Defaults.Write.TextRule == "" || d.Defaults.Review.TextRule == "" {
		t.Error("a does table has no text_rule")
	}
	if !slices.Equal(RoleNames(), []string{"writer", "reviewer", "spec", "plan", "manager", "architect"}) {
		t.Errorf("RoleNames() = %v", RoleNames())
	}
}

// TestParseDataRequiresEveryKey: a literal copy of the tables with one key
// deleted fails the load and names the table and the key.
func TestParseDataRequiresEveryKey(t *testing.T) {
	isolateHome(t)
	if _, err := parseData(miniData); err != nil {
		t.Fatalf("the literal copy does not load: %v", err)
	}
	for name, c := range map[string]struct{ drop, want string }{
		"role":         {"manager = \"m\"\n", `[roles] has no key "manager"`},
		"tier":         {"tier = \"one-shot\"\n", `[seat_defaults] has no key "tier"`},
		"models":       {"models = []\n", `[seat_defaults] has no key "models"`},
		"write rule":   {"[seat_defaults.write]\ntext_rule = \"WRITE\"\n", `[seat_defaults.write] has no key "text_rule"`},
		"review rule":  {"[seat_defaults.review]\ntext_rule = \"REVIEW\"\n", `[seat_defaults.review] has no key "text_rule"`},
		"empty a rule": {"text_rule = \"WRITE\"", "text_rule = \"\""},
	} {
		text := strings.Replace(miniData, c.drop, "", 1)
		if name == "empty a rule" {
			text = strings.Replace(miniData, c.drop, c.want, 1)
			c.want = "must not be empty"
		}
		_, err := parseData(text)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error = %v, want one containing %q", name, err, c.want)
		}
	}
}

// TestParseDataRefusesUnknownKeys: a key no table takes is refused.
func TestParseDataRefusesUnknownKeys(t *testing.T) {
	isolateHome(t)
	for _, extra := range []string{"\n[roles2]\nx = 1\n", "\n[seat_defaults.other]\nx = 1\n"} {
		if _, err := parseData(miniData + extra); err == nil || !strings.Contains(err.Error(), "unknown key") {
			t.Errorf("%q: error = %v, want unknown key", extra, err)
		}
	}
}
