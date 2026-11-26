package quota

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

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
		"kenari": func(url string) Fetcher { return KenariFetcher(nil, url) },
		"zai":    func(url string) Fetcher { return ZaiFetcher(nil, url) },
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

// recordTransport answers every request with the body of its host and records
// the URL and the Authorization header of each request.
type recordTransport struct {
	bodies map[string]string
	seen   []string
}

func (rt *recordTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rt.seen = append(rt.seen, r.URL.String()+" "+r.Header.Get("Authorization"))
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(rt.bodies[r.URL.Host])),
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
