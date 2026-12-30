package provtable

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/quota/internal/claude"
	"github.com/mfh7/anjir/v2/internal/quota/internal/openai"
)

func TestDefaultsMatchTodaysFetchers(t *testing.T) {
	ps, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		lane, url string
		headers   map[string]string
	}{
		"anthropic": {"claude", claude.URL, map[string]string{"Authorization": "Bearer {token}"}},
		"openai":    {"openai", openai.URL, map[string]string{"Authorization": "Bearer {token}", "ChatGPT-Account-Id": "{account_id}"}},
		"kenari":    {"kenari", "https://kenari.id/v1/account/quota", map[string]string{"authorization": "Bearer {token}"}},
		"zai":       {"zai", "https://api.z.ai/api/monitor/usage/quota/limit", map[string]string{"Authorization": "{token}"}},
	}
	if len(ps) != len(want) {
		t.Fatalf("providers = %v, want %d", slices.Sorted(maps.Keys(ps)), len(want))
	}
	for name, w := range want {
		p := ps[name]
		if p.Name != name || p.Lane != w.lane || p.URL != w.url || !reflect.DeepEqual(p.Headers, w.headers) {
			t.Errorf("%s = %q %q %q %v, want %q %q %v", name, p.Name, p.Lane, p.URL, p.Headers, w.lane, w.url, w.headers)
		}
	}
	z := ps["zai"]
	if *z.List != "data.limits" || z.NameAt != "unit" || z.Names["3"] != "5h" || z.Names["6"] != "1wk" || z.NameOther != "u{unit}x{number}" || z.Used != "currentValue" || z.Limit != "usage" || z.ResetsFormat != "unix_ms" {
		t.Errorf("zai map = %+v", z)
	}
	k := ps["kenari"]
	if *k.Keys != "plan.windows" || k.Names["month"] != "1mo" || k.Names["week"] != "1wk" || k.Used != "used_rp" || k.Remaining != "remaining_rp" || k.ResetsFormat != "rfc3339" {
		t.Errorf("kenari map = %+v", k)
	}
	o := ps["openai"]
	if !reflect.DeepEqual(o.Window, []Window{{"rate_limit.primary_window", "5h"}, {"rate_limit.secondary_window", "1wk"}}) || o.UsedPct != "used_percent" || o.Resets != "reset_at" || o.ResetsFormat != "unix_s" {
		t.Errorf("openai map = %+v", o)
	}
	if o.Plan != "plan_type" || k.Plan != "plan.name" || z.Plan != "data.level" {
		t.Errorf("plan paths = %q %q %q, want plan_type, plan.name and data.level", o.Plan, k.Plan, z.Plan)
	}
	a := ps["anthropic"]
	if !reflect.DeepEqual(a.Window, []Window{{"five_hour", "5h"}, {"seven_day", "1wk"}}) || a.UsedPct != "utilization" || a.Resets != "resets_at" || a.ResetsFormat != "rfc3339" || a.Plan != "" {
		t.Errorf("anthropic map = %+v", a)
	}
}

func writeQuota(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "quota.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadMissingOrBrokenFile(t *testing.T) {
	got, warnings, err := Load(filepath.Join(t.TempDir(), "quota.toml"))
	want, _ := Defaults()
	if err != nil || warnings != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("missing file: Load = %v, %v, %v; want the defaults", got, warnings, err)
	}
	path := writeQuota(t, "[provider.zai\n")
	if _, _, err := Load(path); err == nil || !strings.HasPrefix(err.Error(), path+": ") {
		t.Errorf("syntax error: err = %v, want it to start with the path", err)
	}
}

func TestLoadUserTableAddsAndReplacesWhole(t *testing.T) {
	path := writeQuota(t, `cmd = "/bin/quota"
[credential.acme.pi]
env = "ACME_KEY"
[provider.acme]
lane = "acme"
url = "https://acme.example/usage"
headers = { X-Key = "{token}" }
keys = ""
used_pct = "pct"
[provider.zai]
lane = "zai"
url = "https://z.example/q"
window = [{ path = "w", name = "5h" }]
used_pct = "p"
`)
	got, warnings, err := Load(path)
	if err != nil || warnings != nil {
		t.Fatalf("Load: %v %v", warnings, err)
	}
	if a := got["acme"]; a.Name != "acme" || a.Lane != "acme" || a.Headers["X-Key"] != "{token}" || a.Keys == nil || *a.Keys != "" {
		t.Errorf("acme = %+v", a)
	}
	z := got["zai"]
	if z.URL != "https://z.example/q" || z.List != nil || z.Names != nil || z.Headers != nil || z.Used != "" || z.Resets != "" {
		t.Errorf("zai = %+v, want the user table whole, nothing kept from the built-in one", z)
	}
	if len(got) != 5 || got["kenari"].URL != "https://kenari.id/v1/account/quota" {
		t.Errorf("providers = %v", slices.Sorted(maps.Keys(got)))
	}
}

func TestLoadLeavesOutABadUserTable(t *testing.T) {
	path := writeQuota(t, `[provider.leak]
lane = "leak"
url = "https://x.example/u?k={token}"
keys = ""
used_pct = "p"
[provider.openai]
lane = "openai"
url = "https://:443/usage"
keys = ""
used_pct = "p"
[provider.twin]
lane = "zai"
url = "https://x.example/u"
keys = ""
used_pct = "p"
[provider.zai]
lane = "zai"
url = "http://plain.example/u"
keys = ""
used_pct = "p"
[provider.kenari]
lane = "kenari"
url = "https://k.example/u"
keys = ""
used_pct = "p"
colour = "red"
`)
	got, warnings, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	defaults, _ := Defaults()
	if _, ok := got["leak"]; ok {
		t.Error("a url with {token} was kept")
	}
	if _, ok := got["twin"]; ok {
		t.Error("a second provider on lane zai was kept")
	}
	if got["openai"].URL != defaults["openai"].URL {
		t.Errorf("openai url = %q, want the built-in one kept over a url with no hostname", got["openai"].URL)
	}
	if got["zai"].URL != defaults["zai"].URL {
		t.Errorf("zai url = %q, want the built-in one kept over an http table", got["zai"].URL)
	}
	if got["kenari"].URL != "https://k.example/u" {
		t.Errorf("kenari url = %q: an unknown key alone must not drop the table", got["kenari"].URL)
	}
	text := strings.Join(warnings, "\n")
	for _, w := range []string{
		path + `: unknown key "colour" in [provider.kenari]`,
		path + `: [provider.leak] left out: url "https://x.example/u?k={token}": no placeholder may go in the url`,
		path + `: [provider.openai] left out: url "https://:443/usage": want an https url with a host and no user`,
		path + `: [provider.twin] left out: lane "zai" is taken by provider "zai"`,
		path + `: [provider.zai] left out: url "http://plain.example/u": want an https url with a host and no user`,
	} {
		if !strings.Contains(text, w) {
			t.Errorf("warnings lack %q:\n%s", w, text)
		}
	}
	if len(warnings) != 5 {
		t.Errorf("warnings = %d, want 5:\n%s", len(warnings), text)
	}
}

func TestLoadLeavesOutAWronglyTypedTable(t *testing.T) {
	path := writeQuota(t, `[provider.acme]
lane = "acme"
url = "https://acme.example/usage"
keys = ""
used_pct = "p"
[provider.kenari]
lane = 123
[provider.zai]
headers = { Authorization = 123 }
`)
	got, warnings, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	defaults, _ := Defaults()
	if got["acme"].Lane != "acme" || !reflect.DeepEqual(got["kenari"], defaults["kenari"]) || !reflect.DeepEqual(got["zai"], defaults["zai"]) {
		t.Errorf("providers = %+v, want acme added and kenari and zai built in", got)
	}
	if len(warnings) != 2 || !strings.HasPrefix(warnings[0], path+": [provider.kenari] left out: ") || !strings.HasPrefix(warnings[1], path+": [provider.zai] left out: ") {
		t.Errorf("warnings = %q", warnings)
	}
	path = writeQuota(t, "provider = 5\n")
	if got, warnings, err := Load(path); err != nil || len(got) != 4 || len(warnings) != 1 || warnings[0] != path+": [provider] left out: want a table, not Integer" {
		t.Errorf("provider = 5: %d providers, %q, %v", len(got), warnings, err)
	}
}

func TestValidateRefuses(t *testing.T) {
	top := ""
	list := "data"
	ok := Provider{Lane: "x", URL: "https://x.example/u", Keys: &top, UsedPct: "p"}
	if err := Validate(ok); err != nil {
		t.Fatalf("base table: %v", err)
	}
	for _, tc := range []struct {
		name string
		edit func(*Provider)
		want string
	}{
		{"upper-case lane", func(p *Provider) { p.Lane = "X" }, `lane "X"`},
		{"http url", func(p *Provider) { p.URL = "http://x.example/u" }, "want an https url"},
		{"url with a user", func(p *Provider) { p.URL = "https://u:p@x.example/u" }, "want an https url"},
		{"url with no hostname", func(p *Provider) { p.URL = "https://:443/u" }, "want an https url"},
		{"placeholder in url", func(p *Provider) { p.URL = "https://x.example/{account_id}" }, "no placeholder may go in the url"},
		{"header name with a space", func(p *Provider) { p.Headers = map[string]string{"X Key": "v"} }, "is not an HTTP token"},
		{"header value with a newline", func(p *Provider) { p.Headers = map[string]string{"X": "a\r\nHost: evil"} }, "line break"},
		{"header value with NUL", func(p *Provider) { p.Headers = map[string]string{"X": "a\x00b"} }, "line break or NUL"},
		{"unknown placeholder", func(p *Provider) { p.Headers = map[string]string{"X": "{home}"} }, "unknown placeholder {home}"},
		{"unbalanced braces", func(p *Provider) { p.Headers = map[string]string{"X": "{token"} }, "unbalanced braces"},
		{"two window forms", func(p *Provider) { p.List = &list; p.NameAt = "n" }, "exactly one of list, keys and window"},
		{"no window form", func(p *Provider) { p.Keys = nil }, "exactly one of list, keys and window"},
		{"list without name", func(p *Provider) { p.Keys = nil; p.List = &list }, `name ""`},
		{"name outside list", func(p *Provider) { p.NameAt = "n" }, "name and name_other go with list only"},
		{"names with fixed windows", func(p *Provider) {
			p.Keys = nil
			p.Window = []Window{{"a", "5h"}}
			p.Names = map[string]string{"a": "b"}
		}, "names goes with list or keys only"},
		{"bad mapped name", func(p *Provider) { p.Names = map[string]string{"a": "5 h"} }, `window name "5 h"`},
		{"empty name_other field", func(p *Provider) { p.Keys = nil; p.List = &list; p.NameAt = "n"; p.NameOther = "u{}" }, `name_other ""`},
		{"duplicate window name", func(p *Provider) { p.Keys = nil; p.Window = []Window{{"a", "5h"}, {"b", "5h"}} }, `window name "5h"`},
		{"empty window path", func(p *Provider) { p.Keys = nil; p.Window = []Window{{"", "5h"}} }, `window path ""`},
		{"empty path step", func(p *Provider) { p.UsedPct = "a..b" }, `used_pct "a..b"`},
		{"bad keys path", func(p *Provider) { bad := "plan..windows"; p.Keys = &bad }, `keys "plan..windows"`},
		{"bad list path", func(p *Provider) { bad := ".data"; p.Keys = nil; p.List = &bad; p.NameAt = "n" }, `list ".data"`},
		{"two measures", func(p *Provider) { p.Used = "u"; p.Limit = "l" }, "want used_pct, or used with limit"},
		{"limit and remaining", func(p *Provider) { p.UsedPct = ""; p.Used = "u"; p.Limit = "l"; p.Remaining = "r" }, "want used_pct, or used with limit"},
		{"no measure", func(p *Provider) { p.UsedPct = "" }, "want used_pct, or used with limit"},
		{"resets without format", func(p *Provider) { p.Resets = "r" }, `resets_format ""`},
		{"unknown format", func(p *Provider) { p.Resets = "r"; p.ResetsFormat = "unix_ns" }, `resets_format "unix_ns"`},
		{"format without resets", func(p *Provider) { p.ResetsFormat = "unix_s" }, "resets_format without resets"},
		{"empty plan step", func(p *Provider) { p.Plan = "plan..name" }, `plan "plan..name"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := ok
			tc.edit(&p)
			err := Validate(p)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate = %v, want an error with %q", err, tc.want)
			}
		})
	}
}

// TestValidateCmdProvider: a command provider takes lane, cmd, color and display only, and a
// user file can add one.
func TestValidateCmdProvider(t *testing.T) {
	if err := Validate(Provider{Name: "acme", Lane: "acme", Cmd: "/bin/quota-acme"}); err != nil {
		t.Fatalf("lane and cmd: %v", err)
	}
	top := ""
	for _, tc := range []struct {
		name string
		p    Provider
		want string
	}{
		{"blank cmd", Provider{Lane: "acme", Cmd: "  "}, "cmd is blank"},
		{"cmd with url", Provider{Lane: "acme", Cmd: "/bin/q", URL: "https://x.example/u"}, "cmd: a command provider takes lane, cmd, color and display only"},
		{"cmd with keys", Provider{Lane: "acme", Cmd: "/bin/q", Keys: &top}, "cmd: a command provider takes lane, cmd, color and display only"},
		{"cmd with empty headers", Provider{Lane: "acme", Cmd: "/bin/q", Headers: map[string]string{}}, "cmd: a command provider takes lane, cmd, color and display only"},
		{"cmd with a bad lane", Provider{Lane: "A", Cmd: "/bin/q"}, `lane "A"`},
		{"cmd with plan", Provider{Lane: "acme", Cmd: "/bin/q", Plan: "p"}, "cmd: a command provider takes lane, cmd, color and display only"},
	} {
		if err := Validate(tc.p); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err %v, want %q", tc.name, err, tc.want)
		}
	}
	got, warnings, err := Load(writeQuota(t, "[provider.acme]\nlane = \"acme\"\ncmd = \"/bin/quota-acme\"\n"))
	if err != nil || warnings != nil || got["acme"].Cmd != "/bin/quota-acme" || got["acme"].URL != "" {
		t.Fatalf("Load: %+v %v %v", got["acme"], warnings, err)
	}
	// plan = "" is the zero value: a command table with it is kept and reads no plan.
	got, warnings, err = Load(writeQuota(t, "[provider.acme]\nlane = \"acme\"\ncmd = \"/bin/quota-acme\"\nplan = \"\"\n"))
	if err != nil || warnings != nil || got["acme"].Cmd != "/bin/quota-acme" || got["acme"].Plan != "" {
		t.Fatalf("Load with plan = \"\": %+v %v %v", got["acme"], warnings, err)
	}
}

// TestLoadReadsOldOpenAILane: a user [provider.openai] table written while the
// lane was named chatgpt is kept, read as lane openai, with one warning that
// names the new lane; any other table naming chatgpt is a lane of its own.
func TestLoadReadsOldOpenAILane(t *testing.T) {
	path := writeQuota(t, `[provider.openai]
lane = "chatgpt"
url = "https://o.example/usage"
window = [{ path = "w", name = "5h" }]
used_pct = "p"
`)
	got, warnings, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if o := got["openai"]; o.Lane != "openai" || o.URL != "https://o.example/usage" {
		t.Errorf("openai = %+v, want the user table with lane openai", o)
	}
	want := []string{path + `: [provider.openai] lane "chatgpt" is read as "openai"; write lane = "openai"`}
	if !reflect.DeepEqual(warnings, want) {
		t.Errorf("warnings = %q, want %q", warnings, want)
	}
	path = writeQuota(t, `[provider.acme]
lane = "chatgpt"
url = "https://acme.example/usage"
window = [{ path = "w", name = "5h" }]
used_pct = "p"
`)
	got, warnings, err = Load(path)
	if err != nil || warnings != nil || got["acme"].Lane != "chatgpt" {
		t.Errorf("acme: lane %q, warnings %q, err %v; want lane chatgpt, no warning", got["acme"].Lane, warnings, err)
	}
}

func TestValidateWindowSeconds(t *testing.T) {
	seconds := "limit_window_seconds"
	ok := Provider{
		Name:          "acme",
		Lane:          "acme",
		URL:           "https://acme.example/u",
		Window:        []Window{{"w", "5h"}},
		UsedPct:       "p",
		WindowSeconds: &seconds,
	}
	if err := Validate(ok); err != nil {
		t.Fatalf("window_seconds with window: %v", err)
	}
	top := ""
	list := "data"
	badStep := "a..b"
	for _, tc := range []struct {
		name string
		p    Provider
		want string
	}{
		{"with list", Provider{Name: "acme", Lane: "acme", URL: "https://acme.example/u", List: &list, NameAt: "n", UsedPct: "p", WindowSeconds: &seconds}, "window_seconds goes with window only"},
		{"with keys", Provider{Name: "acme", Lane: "acme", URL: "https://acme.example/u", Keys: &top, UsedPct: "p", WindowSeconds: &seconds}, "window_seconds goes with window only"},
		{"empty step", Provider{Name: "acme", Lane: "acme", URL: "https://acme.example/u", Window: []Window{{"w", "5h"}}, UsedPct: "p", WindowSeconds: &badStep}, `window_seconds "a..b"`},
		{"command table", Provider{Name: "acme", Lane: "acme", Cmd: "/bin/q", WindowSeconds: &seconds}, "cmd: a command provider takes lane, cmd, color and display only"},
	} {
		if err := Validate(tc.p); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err %v, want %q", tc.name, err, tc.want)
		}
	}
	ps, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	if got := ps["openai"].WindowSeconds; got == nil || *got != "limit_window_seconds" {
		t.Errorf("embedded openai window_seconds = %v, want limit_window_seconds", got)
	}
	for _, tc := range []struct {
		name, toml, want string
	}{
		{"explicit empty with list", `[provider.acme]
lane = "acme"
url = "https://acme.example/u"
list = "data"
name = "n"
used_pct = "p"
window_seconds = ""
`, "window_seconds goes with window only"},
		{"explicit empty with keys", `[provider.acme]
lane = "acme"
url = "https://acme.example/u"
keys = "data"
used_pct = "p"
window_seconds = ""
`, "window_seconds goes with window only"},
		{"explicit empty with window", `[provider.acme]
lane = "acme"
url = "https://acme.example/u"
window = [{ path = "w", name = "5h" }]
used_pct = "p"
window_seconds = ""
`, `window_seconds ""`},
		{"explicit empty with cmd", `[provider.acme]
lane = "acme"
cmd = "/bin/q"
window_seconds = ""
`, "cmd: a command provider takes lane, cmd, color and display only"},
	} {
		got, warnings, err := Load(writeQuota(t, tc.toml))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := got["acme"]; ok {
			t.Errorf("%s: table with empty window_seconds was kept", tc.name)
		}
		if len(warnings) != 1 || !strings.Contains(warnings[0], tc.want) {
			t.Errorf("%s: warnings = %q, want one with %q", tc.name, warnings, tc.want)
		}
	}
}
