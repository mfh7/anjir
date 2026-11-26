package quota

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

// tableBodies are the bodies the parity test feeds both readers of a provider:
// the fixtures of fetchers_test.go and one body per shape and error class.
var tableBodies = map[string][]string{
	"kenari": {
		kenariBody,
		`{"plan":{"windows":{"week":{"used_rp":57,"remaining_rp":43}}}}`,
		`{"plan":{"windows":{"week":{"used_rp":57.9,"remaining_rp":43.2,"resets_at":null}}}}`,
		`{"plan":{"windows":{"week":{"used_rp":1,"remaining_rp":2,"resets_at":""}}}}`,
		`{"plan":{"windows":{"other":{"used_rp":1,"remaining_rp":2}}}}`,
		`{"plan":{"windows":{"week":{"used_rp":0,"remaining_rp":0}}}}`,
		`{"plan":{"windows":{"week":{"remaining_rp":2}}}}`,
		`{"plan":{"windows":{"week":{"used_rp":null,"remaining_rp":2}}}}`,
		`{"plan":{"windows":{"week":{"used_rp":"1","remaining_rp":2}}}}`,
		`{"plan":{"windows":{"week":{"used_rp":true,"remaining_rp":2}}}}`,
		`{"plan":{"windows":{"week":{"used_rp":1,"remaining_rp":2,"resets_at":"soon"}}}}`,
		`{"plan":{"windows":{"week":{"used_rp":1,"remaining_rp":2,"resets_at":5}}}}`,
		`{"plan":{"windows":{"week":{"used_rp":1,"remaining_rp":2,"resets_at":true}}}}`,
		`{"plan":{"windows":{"week":[1]}}}`,
		`{"plan":{"windows":{}}}`,
		`{"plan":{"windows":[]}}`,
		`{"plan":[]}`,
		`{}`,
		`[]`,
		`null`,
		`{"plan":`,
		`nonsense`,
	},
	"anthropic": {
		claudeBody,
		`{"five_hour":{"utilization":9,"resets_at":"2026-12-01T00:00:00Z"}}`,
		`{"seven_day":{"utilization":35.5}}`,
		`{"five_hour":{"utilization":0,"resets_at":null}}`,
		`{"five_hour":{"utilization":1,"resets_at":""}}`,
		`{"five_hour":{"utilization":1,"resets_at":0}}`,
		`{"five_hour":{"utilization":1,"resets_at":0.0e5}}`,
		`{"five_hour":{"utilization":1,"resets_at":false}}`,
		`{"five_hour":{"utilization":1,"resets_at":true}}`,
		`{"five_hour":{"utilization":1,"resets_at":5}}`,
		`{"five_hour":{"utilization":1,"resets_at":"soon"}}`,
		`{"five_hour":{"utilization":1,"resets_at":"2026-12-01T00:00:00.581253+07:00"}}`,
		`{"five_hour":{"utilization":1,"resets_at":"0000-12-31T23:00:00-02:00"}}`,
		`{"five_hour":{"utilization":1,"resets_at":"9999-12-31T23:00:00-02:00"}}`,
		`{"five_hour":{"utilization":1,"resets_at":[1]}}`,
		`{"five_hour":{"utilization":1,"resets_at":{}}}`,
		`{"five_hour":{"resets_at":"2026-12-01T00:00:00Z"}}`,
		`{"five_hour":{"utilization":null}}`,
		`{"five_hour":{"utilization":"9"}}`,
		`{"five_hour":{"utilization":true}}`,
		`{"five_hour":{"utilization":[9]}}`,
		`{"five_hour":{"utilization":1e400}}`,
		`{"five_hour":{"utilization":-5}}`,
		`{"five_hour":{"utilization":150}}`,
		`{"five_hour":5}`,
		`{"five_hour":null}`,
		`{"five_hour":[]}`,
		`{"five_hour":{}}`,
		`{"seven_day_opus":{"utilization":1}}`,
		`{}`,
		`[]`,
		`null`,
		`5`,
		``,
		`{"five_hour":`,
		`nonsense`,
	},
	"openai": {
		openAIBody,
		`{"rate_limit":{"primary_window":{"used_percent":40,"reset_at":1796083200}}}`,
		`{"rate_limit":{"secondary_window":{"used_percent":70.5}}}`,
		`{"rate_limit":{"primary_window":{"used_percent":0,"reset_at":null}}}`,
		`{"rate_limit":{"primary_window":{"used_percent":1,"reset_at":"soon"}}}`,
		`{"rate_limit":{"primary_window":{"used_percent":1,"reset_at":true}}}`,
		`{"rate_limit":{"primary_window":{"used_percent":1,"reset_at":1.5}}}`,
		`{"rate_limit":{"primary_window":{"used_percent":1,"reset_at":0}}}`,
		`{"rate_limit":{"primary_window":{"used_percent":1,"reset_at":-1}}}`,
		`{"rate_limit":{"primary_window":{"used_percent":1,"reset_at":1e20}}}`,
		`{"rate_limit":{"primary_window":{"used_percent":1,"reset_at":-1e20}}}`,
		`{"rate_limit":{"primary_window":{"reset_at":1}}}`,
		`{"rate_limit":{"primary_window":{"used_percent":null}}}`,
		`{"rate_limit":{"primary_window":{"used_percent":"40"}}}`,
		`{"rate_limit":{"primary_window":{"used_percent":true}}}`,
		`{"rate_limit":{"primary_window":{"used_percent":[1]}}}`,
		`{"rate_limit":{"primary_window":{"used_percent":1e400}}}`,
		`{"rate_limit":{"primary_window":{"used_percent":-5}}}`,
		`{"rate_limit":{"primary_window":{"used_percent":150}}}`,
		`{"rate_limit":{"primary_window":5}}`,
		`{"rate_limit":{"primary_window":null}}`,
		`{"rate_limit":{"primary_window":[]}}`,
		`{"rate_limit":{"primary_window":{}}}`,
		`{"rate_limit":{"other_window":{"used_percent":1}}}`,
		`{"rate_limit":{}}`,
		`{"rate_limit":[]}`,
		`{"rate_limit":null}`,
		`{"rate_limit":5}`,
		`{}`,
		`[]`,
		`null`,
		`5`,
		``,
		`{"rate_limit":`,
		`nonsense`,
	},
	"zai": {
		zaiBody,
		`{"data":{"limits":[{"unit":5,"number":2,"usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":5.5,"number":2,"usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":"3","number":2,"usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":null,"number":null,"usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":3,"number":2.5,"usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":5,"number":2.5,"usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":5,"number":"x","usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":5,"usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":1e1,"number":2,"usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":-0,"number":2,"usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":9007199254740993,"number":2,"usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":true,"number":2,"usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":6.0,"number":1,"usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":3,"usage":1,"currentValue":0,"nextResetTime":1e20}]}}`,
		`{"data":{"limits":[{"unit":3,"usage":1e19,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":3,"number":1e3,"usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":3,"number":"x","usage":1,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":3,"usage":1.9,"currentValue":0.5,"nextResetTime":"x"}]}}`,
		`{"data":{"limits":[{"unit":3,"usage":1,"currentValue":0,"nextResetTime":null}]}}`,
		`{"data":{"limits":[{"unit":3,"usage":1,"currentValue":0,"nextResetTime":1.5}]}}`,
		`{"data":{"limits":[{"unit":3,"usage":1}]}}`,
		`{"data":{"limits":[{"unit":3,"usage":"1","currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":3,"usage":null,"currentValue":0}]}}`,
		`{"data":{"limits":[{"unit":3,"usage":false,"currentValue":0}]}}`,
		`{"data":{"limits":[1]}}`,
		`{"data":{"limits":[]}}`,
		`{"data":{"limits":{}}}`,
		`{"data":[]}`,
		`{}`,
		`[]`,
		`null`,
		`{"data":`,
	},
}

// TestTableFetcherMatchesOldFetchers feeds every body of tableBodies to the old
// reader and to the table reader of its provider and compares the lines, read
// time aside, and the reason of the error.
func TestTableFetcherMatchesOldFetchers(t *testing.T) {
	ps, err := provtable.Defaults()
	if err != nil {
		t.Fatal(err)
	}
	old := map[string]func(url string) Fetcher{
		"kenari":    func(url string) Fetcher { return KenariFetcher(nil, url) },
		"anthropic": func(url string) Fetcher { return claudeAPI(nil, url) },
		"openai":    func(url string) Fetcher { return OpenAIFetcher(nil, url, "") },
		"zai":       func(url string) Fetcher { return ZaiFetcher(nil, url) },
	}
	for name, bodies := range tableBodies {
		for _, body := range bodies {
			srv := newQuotaServer(t, body)
			p := ps[name]
			p.URL = srv.srv.URL
			c := Credential{Account: "pi", Token: "tok"}
			ol, oerr := old[name](srv.srv.URL)(context.Background(), c)
			nl, nerr := TableFetcher(nil, p)(context.Background(), c)
			if got, want := tableResult(nl, nerr), tableResult(ol, oerr); got != want {
				t.Errorf("%s %s:\n table %s\n old   %s", name, body, got, want)
			}
		}
	}
}

// tableResult is lines and err as one comparable text: each line with its
// read time fixed, then the reason of err, or "nil".
func tableResult(lines []Line, err error) string {
	var b strings.Builder
	for _, l := range lines {
		l.ReadAt = testNow
		fmt.Fprintf(&b, "%+v; ", l)
	}
	if err == nil {
		return b.String() + "nil"
	}
	return b.String() + Reason(err)
}

// TestTableFetcherKnownDifferences pins the bodies where the table reader
// differs from the old one: kenari's resets_at 0 or false is no reset time,
// as for anthropic, where the old reader refused it; and an unmapped zai unit
// prints its number, and a string unit, in the engine's JSON form.
func TestTableFetcherKnownDifferences(t *testing.T) {
	ps, err := provtable.Defaults()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, body, window string }{
		{"kenari", `{"plan":{"windows":{"week":{"used_rp":1,"remaining_rp":2,"resets_at":0}}}}`, "1wk"},
		{"kenari", `{"plan":{"windows":{"week":{"used_rp":1,"remaining_rp":2,"resets_at":false}}}}`, "1wk"},
		{"zai", `{"data":{"limits":[{"unit":5,"number":1e3,"usage":1,"currentValue":0}]}}`, "u5x1000"},
		{"zai", `{"data":{"limits":[{"unit":5,"number":[1, 2],"usage":1,"currentValue":0}]}}`, "u5x[1,2]"},
		{"zai", `{"data":{"limits":[{"unit":5,"number":{"a": 1},"usage":1,"currentValue":0}]}}`, `u5x{"a":1}`},
		{"zai", `{"data":{"limits":[{"unit":"a\u00e9","number":2,"usage":1,"currentValue":0}]}}`, `u"aé"x2`},
		// A reset number that underflows to zero is no reset time, as v1 reads
		// it; today's anthropic parser refuses it (D-1332).
		{"anthropic", `{"five_hour":{"utilization":1,"resets_at":1e-999}}`, "5h"},
		{"anthropic", `{"five_hour":{"utilization":1,"resets_at":-1e-999}}`, "5h"},
	}
	for _, c := range cases {
		srv := newQuotaServer(t, c.body)
		p := ps[c.name]
		p.URL = srv.srv.URL
		lines, err := TableFetcher(nil, p)(context.Background(), Credential{Account: "pi", Token: "tok"})
		if err != nil || len(lines) != 1 || lines[0].Window != c.window || !lines[0].Resets.IsZero() {
			t.Errorf("%s %s: lines %+v, err %v; want one window %q with no reset time", c.name, c.body, lines, err, c.window)
		}
	}
}

// recordTransport answers every request with the body of its host and path,
// else of its host, and records the URL, the Authorization header and any
// ChatGPT-Account-Id header of each request. A status of 0 is 200.
type recordTransport struct {
	bodies map[string]string
	status int
	seen   []string
}

func (rt *recordTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	seen := r.URL.String() + " " + r.Header.Get("Authorization")
	if acct := r.Header.Get("ChatGPT-Account-Id"); acct != "" {
		seen += " " + acct
	}
	rt.seen = append(rt.seen, seen)
	status := rt.status
	if status == 0 {
		status = http.StatusOK
	}
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(rt.body(r))),
		Header:     http.Header{},
		Request:    r,
	}, nil
}

// TestDefaultFetchersReadTheTable: the default kenari and zai fetchers read
// the URL and the header template of the embedded table, and parse with the
// engine: the bodies are ones only the table reader reads this way (a kenari
// resets_at of 0, a zai number in exponent form; TestTableFetcherKnownDifferences).
// No test of this package runs in parallel, so swapping http.DefaultTransport
// reaches only this test.
func TestDefaultFetchersReadTheTable(t *testing.T) {
	rt := &recordTransport{bodies: map[string]string{
		"kenari.id": `{"plan":{"windows":{"week":{"used_rp":1,"remaining_rp":3,"resets_at":0}}}}`,
		"api.z.ai":  `{"data":{"limits":[{"unit":5,"number":1e3,"usage":1,"currentValue":0}]}}`,
	}}
	saved := http.DefaultTransport
	http.DefaultTransport = rt
	t.Cleanup(func() { http.DefaultTransport = saved })
	fetchers := DefaultFetchers(t.TempDir())
	cases := []struct {
		provider, token, seen string
		windows               []string
	}{
		{"kenari", "k-key", "https://kenari.id/v1/account/quota Bearer k-key", []string{"1wk"}},
		{"zai", "z-key", "https://api.z.ai/api/monitor/usage/quota/limit z-key", []string{"u5x1000"}},
	}
	for _, c := range cases {
		rt.seen = nil
		lines, err := fetchers[c.provider](context.Background(), Credential{Account: "pi", Token: c.token})
		if err != nil {
			t.Fatalf("%s: %v", c.provider, err)
		}
		var got []string
		for _, l := range lines {
			got = append(got, l.Window)
		}
		if !slices.Equal(got, c.windows) || !slices.Equal(rt.seen, []string{c.seen}) {
			t.Errorf("%s: windows %q, requests %q; want %q and [%q]", c.provider, got, rt.seen, c.windows, c.seen)
		}
	}
}

// TestBuiltinTableFetcherErrors: a table that did not load, and a provider the
// table lacks, give a fetcher that returns that error and reads nothing.
func TestBuiltinTableFetcherErrors(t *testing.T) {
	loadErr := errors.New("parse embedded providers.toml: boom")
	if _, err := builtinTableFetcher(nil, loadErr, "zai")(context.Background(), Credential{}); err != loadErr {
		t.Errorf("load error: err = %v, want %v", err, loadErr)
	}
	_, err := builtinTableFetcher(map[string]provtable.Provider{}, nil, "zai")(context.Background(), Credential{})
	if err == nil || err.Error() != `no built-in provider "zai"` {
		t.Errorf(`missing provider: err = %v, want no built-in provider "zai"`, err)
	}
}

// body is the answer to r: by host and path, else by host.
func (rt *recordTransport) body(r *http.Request) string {
	if b, ok := rt.bodies[r.URL.Host+r.URL.Path]; ok {
		return b
	}
	return rt.bodies[r.URL.Host]
}

// TestDefaultOpenAIReadsTheTable: the default openai fetcher sends the table's
// URL and both headers, and parses with the engine (its error text names openai).
func TestDefaultOpenAIReadsTheTable(t *testing.T) {
	rt := &recordTransport{bodies: map[string]string{"chatgpt.com": openAIBody}}
	saved := http.DefaultTransport
	http.DefaultTransport = rt
	t.Cleanup(func() { http.DefaultTransport = saved })
	lines, err := DefaultFetchers(t.TempDir())["openai"](context.Background(),
		Credential{Harness: "codex", Account: "codex", Token: "o-key", AccountID: "acct-1"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range lines {
		got = append(got, fmt.Sprintf("%s %s %g %s", l.Lane, l.Window, l.UsedPct, l.Source))
	}
	want := []string{"chatgpt 5h 40 api", "chatgpt 1wk 70.5 api"}
	seen := []string{"https://chatgpt.com/backend-api/wham/usage Bearer o-key acct-1"}
	if !slices.Equal(got, want) || !slices.Equal(rt.seen, seen) {
		t.Errorf("lines %q, requests %q; want %q and %q", got, rt.seen, want, seen)
	}
	rt.bodies["chatgpt.com"] = `{"rate_limit":{"primary_window":{}}}`
	_, err = DefaultFetchers(t.TempDir())["openai"](context.Background(), Credential{Harness: "pi", Token: "o-key"})
	if want := "openai used_percent is missing: response is not the expected shape"; err == nil || err.Error() != want {
		t.Errorf("window without used_percent: err %v, want %q", err, want)
	}
}

// TestDefaultOpenAIRolloutFallback: when the table read fails, a codex lane
// reads the newest rollout under home's .codex/sessions as a stale reading; a
// pi lane keeps the API error.
func TestDefaultOpenAIRolloutFallback(t *testing.T) {
	rt := &recordTransport{bodies: map[string]string{}, status: http.StatusUnauthorized}
	saved := http.DefaultTransport
	http.DefaultTransport = rt
	t.Cleanup(func() { http.DefaultTransport = saved })
	home := t.TempDir()
	mod := writeRollout(t, filepath.Join(home, ".codex", "sessions"), "rollout-1.jsonl", rolloutLine,
		time.Date(2026, 11, 22, 3, 30, 0, 0, time.UTC))
	fetch := DefaultFetchers(home)["openai"]
	lines, err := fetch(context.Background(), Credential{Harness: "codex", Account: "codex", Token: "c-key"})
	if err != nil || len(lines) != 2 || lines[0].Source != "rollout" || !lines[0].ReadAt.Equal(mod) {
		t.Fatalf("codex lane: lines %+v, err %v; want two rollout lines read at %v", lines, err, mod)
	}
	_, err = fetch(context.Background(), Credential{Harness: "pi", Account: "pi", Token: "p-key"})
	if err == nil || Reason(err) != "HTTP 401" {
		t.Errorf("pi lane: err %v, want the HTTP 401", err)
	}
}

// TestDefaultAnthropicReadsTheTable: a token credential (no config dir, so no
// login and no gate) reads the table's URL and header with the engine (its
// error text names anthropic).
func TestDefaultAnthropicReadsTheTable(t *testing.T) {
	rt := &recordTransport{bodies: map[string]string{"api.anthropic.com": claudeBody}}
	saved := http.DefaultTransport
	http.DefaultTransport = rt
	t.Cleanup(func() { http.DefaultTransport = saved })
	fetch := DefaultFetchers(t.TempDir())["anthropic"]
	lines, err := fetch(context.Background(), Credential{Harness: "claude", Account: "claude", Token: "a-key"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range lines {
		got = append(got, fmt.Sprintf("%s %s %g %s", l.Lane, l.Window, l.UsedPct, l.Source))
	}
	want := []string{"claude 5h 9 api", "claude 1wk 35.5 api"}
	seen := []string{"https://api.anthropic.com/api/oauth/usage Bearer a-key"}
	if !slices.Equal(got, want) || !slices.Equal(rt.seen, seen) {
		t.Errorf("lines %q, requests %q; want %q and %q", got, rt.seen, want, seen)
	}
	rt.bodies["api.anthropic.com"] = `{"five_hour":{}}`
	_, err = fetch(context.Background(), Credential{Harness: "claude", Token: "a-key"})
	if want := "anthropic utilization is missing: response is not the expected shape"; err == nil || err.Error() != want {
		t.Errorf("window without utilization: err %v, want %q", err, want)
	}
}

// TestDefaultAnthropicLogsInThroughGate: a profile credential reads its login
// from the config dir (the Keychain refuses under test), asks the profile
// endpoint through the gate, then reads the usage with the same login; a
// config dir that does not exist is no-key and sends nothing.
func TestDefaultAnthropicLogsInThroughGate(t *testing.T) {
	rt := &recordTransport{bodies: map[string]string{
		"api.anthropic.com/api/oauth/profile": activeProfileBody,
		"api.anthropic.com/api/oauth/usage":   claudeBody,
	}}
	saved := http.DefaultTransport
	http.DefaultTransport = rt
	t.Cleanup(func() { http.DefaultTransport = saved })
	home := t.TempDir()
	dir := filepath.Join(home, ".claude")
	writeClaudeLogin(t, dir, "f-test", time.Now().Add(time.Hour))
	fetch := DefaultFetchers(home)["anthropic"]
	lines, err := fetch(context.Background(), Credential{Harness: "claude", Account: "claude", ConfigDir: dir})
	if err != nil || len(lines) != 2 {
		t.Fatalf("lines %+v, err %v; want the two windows of claudeBody", lines, err)
	}
	seen := []string{
		"https://api.anthropic.com/api/oauth/profile Bearer f-test",
		"https://api.anthropic.com/api/oauth/usage Bearer f-test",
	}
	if !slices.Equal(rt.seen, seen) {
		t.Errorf("requests %q, want %q", rt.seen, seen)
	}
	rt.seen = nil
	_, err = fetch(context.Background(), Credential{Harness: "claude", ConfigDir: filepath.Join(home, "none")})
	if !errors.Is(err, ErrNoKey) || len(rt.seen) != 0 {
		t.Errorf("missing config dir: err %v, requests %q; want no-key and none", err, rt.seen)
	}
}
