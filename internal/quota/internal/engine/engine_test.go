package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/claude"
	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
	"github.com/mfh7/anjir/v2/internal/quota/internal/openai"
	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

func provider(t *testing.T, name string) provtable.Provider {
	t.Helper()
	ps, err := provtable.Defaults()
	if err != nil {
		t.Fatal(err)
	}
	return ps[name]
}

// sec drops what a machine line does not print: the zone and sub-seconds.
func sec(ts time.Time) time.Time {
	if ts.IsZero() {
		return time.Time{}
	}
	return ts.UTC().Truncate(time.Second)
}

// TestParseMatchesTodaysParsers feeds one literal body per built-in provider
// to the engine and wants the windows today's parser of that provider reads;
// kenari's and zai's are literals, the windows their removed parsers read.
func TestParseMatchesTodaysParsers(t *testing.T) {
	zaiBody := `{"data":{"limits":[{"unit":3,"number":5,"currentValue":120,"usage":2000,"nextResetTime":1764150000000},{"unit":6,"number":1,"currentValue":10004.7,"usage":10000},{"unit":9,"number":2,"currentValue":1,"usage":2,"nextResetTime":"x"}]}}`
	kenariBody := `{"plan":{"windows":{"week":{"used_rp":10,"remaining_rp":90,"resets_at":"2026-12-02T18:03:17Z"},"month":{"used_rp":5.9,"remaining_rp":0,"resets_at":null},"day":{"used_rp":1,"remaining_rp":3}}}}`
	openaiBody := `{"rate_limit":{"primary_window":{"used_percent":12.5,"reset_at":1764180000},"secondary_window":{"used_percent":0,"reset_at":null}}}`
	claudeBody := `{"five_hour":{"utilization":18,"resets_at":"2026-11-26T13:49:59.123+07:00"},"seven_day":{"utilization":39.5,"resets_at":null}}`

	check(t, "zai", zaiBody, []Window{
		{Name: "5h", Used: 120, Limit: 2000, HasUsed: true, Resets: time.UnixMilli(1764150000000).UTC()},
		{Name: "1wk", Used: 10004, Limit: 10000, HasUsed: true},
		{Name: "u9x2", Used: 1, Limit: 2, HasUsed: true},
	})
	check(t, "kenari", kenariBody, []Window{
		{Name: "day", UsedPct: 25, HasUsedPct: true, Remaining: 3, HasRemaining: true},
		{Name: "1mo", UsedPct: 100, HasUsedPct: true, HasRemaining: true},
		{Name: "1wk", UsedPct: 10, HasUsedPct: true, Remaining: 90, HasRemaining: true, Resets: time.Date(2026, 12, 2, 18, 3, 17, 0, time.UTC)},
	})

	var want []Window
	ow, err := openai.Parse([]byte(openaiBody))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range ow {
		want = append(want, Window{Name: w.Name, UsedPct: w.UsedPct, HasUsedPct: true, Resets: sec(w.Resets)})
	}
	check(t, "openai", openaiBody, want)

	want = nil
	cw, err := claude.Parse([]byte(claudeBody))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range cw {
		want = append(want, Window{Name: w.Name, UsedPct: w.UsedPct, HasUsedPct: true, Resets: sec(w.Resets)})
	}
	check(t, "anthropic", claudeBody, want)
}

func check(t *testing.T, name, body string, want []Window) {
	t.Helper()
	got, err := Parse(provider(t, name), []byte(body))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	for i := range got {
		got[i].Resets = sec(got[i].Resets)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %+v\nwant %+v", name, got, want)
	}
}

func TestParseNames(t *testing.T) {
	z := provider(t, "zai")
	got, err := Parse(z, []byte(`{"data":{"limits":[{"number":2,"currentValue":1,"usage":2},{"unit":"3","number":1,"currentValue":1,"usage":2},{"unit":5.5,"number":1,"currentValue":1,"usage":2}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, w := range got {
		names = append(names, w.Name)
	}
	if want := []string{"ux2", `u"3"x1`, "u5.5x1"}; !reflect.DeepEqual(names, want) {
		t.Errorf("names = %q, want %q", names, want)
	}
	z.NameOther = ""
	if got, _ := Parse(z, []byte(`{"data":{"limits":[{"unit":7,"currentValue":1,"usage":2}]}}`)); len(got) != 1 || got[0].Name != "7" {
		t.Errorf("no name_other: %+v, want the raw name 7", got)
	}
}

func TestParseRefuses(t *testing.T) {
	for _, tc := range []struct {
		provider, body, want string
	}{
		{"zai", `[]`, "zai usage response is not an object"},
		{"zai", `null`, "zai usage response is not an object"},
		{"zai", `{"data":{"limits":[{"currentValue":1e400,"usage":2}]}}`, "zai usage response is not readable"},
		{"zai", `{}`, "no zai usage windows"},
		{"zai", `{"data":{"limits":[]}}`, "no zai usage windows"},
		{"zai", `{"data":{"limits":{}}}`, "no zai usage windows"},
		{"kenari", `{"plan":{"windows":{}}}`, "no kenari usage windows"},
		{"openai", `{"rate_limit":{}}`, "no openai usage windows"},
		{"zai", `{"data":{"limits":[5]}}`, "zai usage window is not an object"},
		{"zai", `{"data":{"limits":[{"usage":2}]}}`, "zai currentValue is missing"},
		{"zai", `{"data":{"limits":[{"currentValue":true,"usage":2}]}}`, "zai currentValue is missing"},
		{"zai", `{"data":{"limits":[{"currentValue":"1","usage":2}]}}`, "zai currentValue is not a finite number"},
		{"kenari", `{"plan":{"windows":{"week":{"used_rp":0,"remaining_rp":0}}}}`, "kenari usage window has zero denominator"},
		{"kenari", `{"plan":{"windows":{"week":{"used_rp":1,"remaining_rp":1,"resets_at":"soon"}}}}`, "kenari resets_at is not a timestamp"},
		{"anthropic", `{"five_hour":{"utilization":1,"resets_at":5}}`, "anthropic resets_at is not a timestamp"},
		{"anthropic", `{"five_hour":{"utilization":1,"resets_at":true}}`, "anthropic resets_at is not a timestamp"},
		{"openai", `{"rate_limit":{"primary_window":{"used_percent":1,"reset_at":1e300}}}`, "openai reset_at is not representable"},
		{"anthropic", `{"five_hour":{"utilization":1,"resets_at":"9999-12-31T23:00:00-02:00"}}`, "anthropic resets_at is not representable"},
		{"kenari", `{"plan":{"windows":{"week":{"used_rp":1,"remaining_rp":1,"resets_at":"9999-12-31T23:00:00-02:00"}}}}`, "kenari resets_at is not representable"},
	} {
		_, err := Parse(provider(t, tc.provider), []byte(tc.body))
		if !errors.Is(err, httpget.ErrShape) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %s: err = %v, want ErrShape with %q", tc.provider, tc.body, err, tc.want)
		}
	}
	var se *json.SyntaxError
	if _, err := Parse(provider(t, "zai"), []byte(`{`)); !errors.As(err, &se) || errors.Is(err, httpget.ErrShape) {
		t.Errorf("syntax error = %v, want a *json.SyntaxError that is not ErrShape", err)
	}
}

func TestParseResetsWithoutTime(t *testing.T) {
	for _, tc := range []struct{ provider, body string }{
		{"anthropic", `{"five_hour":{"utilization":1,"resets_at":0}}`},
		{"anthropic", `{"five_hour":{"utilization":1,"resets_at":false}}`},
		{"anthropic", `{"five_hour":{"utilization":1,"resets_at":""}}`},
		{"anthropic", `{"five_hour":{"utilization":1}}`},
		{"zai", `{"data":{"limits":[{"unit":3,"currentValue":1,"usage":2,"nextResetTime":null}]}}`},
		{"openai", `{"rate_limit":{"primary_window":{"used_percent":1,"reset_at":"x"}}}`},
	} {
		got, err := Parse(provider(t, tc.provider), []byte(tc.body))
		if err != nil || len(got) != 1 || !got[0].Resets.IsZero() {
			t.Errorf("%s %s = %+v, %v; want one window with no reset time", tc.provider, tc.body, got, err)
		}
	}
}

func TestReadFillsHeaders(t *testing.T) {
	var seen []http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Clone())
		if r.Header.Get("Authorization") == "Bearer bad" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`{"rate_limit":{"primary_window":{"used_percent":7}}}`))
	}))
	defer srv.Close()
	p := provider(t, "openai")
	p.URL = srv.URL
	got, err := Read(context.Background(), srv.Client(), p, "tok", "acct")
	if err != nil || len(got) != 1 || got[0].Name != "5h" || got[0].UsedPct != 7 {
		t.Fatalf("Read = %+v, %v", got, err)
	}
	if _, err := Read(context.Background(), srv.Client(), p, "tok", ""); err != nil {
		t.Fatal(err)
	}
	_, err = Read(context.Background(), srv.Client(), p, "bad", "acct")
	var status *httpget.StatusError
	if !errors.As(err, &status) || status.Code != 401 || strings.Contains(err.Error(), "bad") || strings.Contains(err.Error(), "acct") {
		t.Errorf("401 err = %v, want a StatusError with no header value", err)
	}
	if len(seen) != 3 || seen[0].Get("Authorization") != "Bearer tok" || seen[0].Get("ChatGPT-Account-Id") != "acct" {
		t.Fatalf("headers = %v", seen)
	}
	if _, ok := seen[1]["Chatgpt-Account-Id"]; ok {
		t.Errorf("an empty account id still sent the header: %v", seen[1])
	}
}

// TestParseResetsRFC3339InUTCSeconds: an RFC 3339 reset time is read as UTC
// whole seconds, as the anthropic and kenari parsers read it.
func TestParseResetsRFC3339InUTCSeconds(t *testing.T) {
	got, err := Parse(provider(t, "anthropic"), []byte(`{"five_hour":{"utilization":1,"resets_at":"2026-11-26T13:49:59.987+07:00"}}`))
	want := time.Date(2026, 11, 26, 6, 49, 59, 0, time.UTC)
	if err != nil || len(got) != 1 || got[0].Resets != want {
		t.Errorf("windows %+v, err %v; want one window resetting at %v exactly", got, err, want)
	}
}

// TestParsePlan: the string at the table's plan path goes on every window of
// the body; a missing value, a number or a table without plan gives "".
func TestParsePlan(t *testing.T) {
	p := provider(t, "openai")
	body := `{"plan_type":"plus","rate_limit":{"primary_window":{"used_percent":17},"secondary_window":{"used_percent":3}}}`
	ws, err := Parse(p, []byte(body))
	if err != nil || len(ws) != 2 || ws[0].Plan != "plus" || ws[1].Plan != "plus" {
		t.Fatalf("Parse = %+v, %v; want plan plus on both windows", ws, err)
	}
	for _, b := range []string{
		`{"rate_limit":{"primary_window":{"used_percent":17}}}`,
		`{"plan_type":5,"rate_limit":{"primary_window":{"used_percent":17}}}`,
	} {
		if ws, err := Parse(p, []byte(b)); err != nil || ws[0].Plan != "" {
			t.Errorf("Parse(%s) = %+v, %v; want no plan", b, ws, err)
		}
	}
	p.Plan = ""
	if ws, err := Parse(p, []byte(body)); err != nil || ws[0].Plan != "" {
		t.Errorf("no plan path: Parse = %+v, %v; want no plan", ws, err)
	}
}

func TestParseNullWindow(t *testing.T) {
	for _, tc := range []struct {
		name, provider, body string
		wantNames            []string
	}{
		{"openai primary full", "openai", `{"rate_limit":{"primary_window":{"used_percent":10,"reset_at":1764180000},"secondary_window":null}}`, []string{"5h"}},
		{"openai secondary full", "openai", `{"rate_limit":{"primary_window":null,"secondary_window":{"used_percent":20,"reset_at":1796083200}}}`, []string{"1wk"}},
		{"anthropic five hour full", "anthropic", `{"five_hour":{"utilization":9,"resets_at":"2026-12-01T00:00:00Z"},"seven_day":null}`, []string{"5h"}},
		{"anthropic seven day full", "anthropic", `{"five_hour":null,"seven_day":{"utilization":35.5,"resets_at":"2026-12-03T10:00:00Z"}}`, []string{"1wk"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws, err := Parse(provider(t, tc.provider), []byte(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, w := range ws {
				got = append(got, w.Name)
			}
			if !reflect.DeepEqual(got, tc.wantNames) {
				t.Errorf("names = %q, want %q", got, tc.wantNames)
			}
		})
	}
	for _, tc := range []struct{ provider, body string }{
		{"openai", `{"rate_limit":{"primary_window":null,"secondary_window":null}}`},
		{"anthropic", `{"five_hour":null,"seven_day":null}`},
	} {
		_, err := Parse(provider(t, tc.provider), []byte(tc.body))
		want := "no " + tc.provider + " usage windows in response"
		if !errors.Is(err, httpget.ErrShape) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s all null: err = %v, want ErrShape with %q", tc.provider, err, want)
		}
	}
	for _, tc := range []struct{ provider, path string }{
		{"openai", `{"rate_limit":{"primary_window":%s}}`},
		{"anthropic", `{"five_hour":%s}`},
	} {
		for _, bad := range []string{"5", `"x"`, "true", "[1]"} {
			body := fmt.Sprintf(tc.path, bad)
			_, err := Parse(provider(t, tc.provider), []byte(body))
			want := tc.provider + " usage window is not an object"
			if !errors.Is(err, httpget.ErrShape) || !strings.Contains(err.Error(), want) {
				t.Errorf("%s %s: err = %v, want ErrShape with %q", tc.provider, body, err, want)
			}
		}
	}
	for _, tc := range []struct{ provider, body, want string }{
		{"zai", `{"data":{"limits":[null]}}`, "zai usage window is not an object"},
		{"kenari", `{"plan":{"windows":{"week":null}}}`, "kenari usage window is not an object"},
	} {
		_, err := Parse(provider(t, tc.provider), []byte(tc.body))
		if !errors.Is(err, httpget.ErrShape) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %s: err = %v, want ErrShape with %q", tc.provider, tc.body, err, tc.want)
		}
	}
}

func TestParseWindowNames(t *testing.T) {
	p := provider(t, "openai")
	names := func(ws []Window) []string {
		var out []string
		for _, w := range ws {
			out = append(out, w.Name)
		}
		return out
	}
	ws, err := Parse(p, []byte(`{"plan_type":"plus","rate_limit":{"primary_window":{"used_percent":12.5,"reset_at":1764180000,"limit_window_seconds":18000},"secondary_window":{"used_percent":70.5,"reset_at":1796083200,"limit_window_seconds":604800}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := names(ws), []string{"5h", "1wk"}; !reflect.DeepEqual(got, want) {
		t.Errorf("account A names = %q, want %q", got, want)
	}
	ws, err = Parse(p, []byte(`{"plan_type":"free","rate_limit":{"primary_window":{"used_percent":0,"reset_at":1764180000,"limit_window_seconds":2592000},"secondary_window":null}}`))
	wantReset := time.Unix(1764180000, 0).UTC()
	if err != nil || len(ws) != 1 || ws[0].Name != "1mo" || ws[0].UsedPct != 0 || !ws[0].HasUsedPct || ws[0].Resets != wantReset || ws[0].Plan != "free" {
		t.Errorf("account B = %+v, err %v; want one 1mo window at 0 percent resetting at %v with plan free", ws, err, wantReset)
	}
	for _, tc := range []struct {
		seconds, want string
	}{
		{"18000", "5h"},
		{"604800", "1wk"},
		{"2592000", "1mo"},
		{"5184000", "2mo"},
		{"1209600", "2wk"},
		{"86400", "1d"},
		{"172800", "2d"},
		{"3600", "1hr"},
		{"7200", "2hr"},
		{"60", "1min"},
		{"300", "5min"},
		{"5400", "90min"},
	} {
		body := fmt.Sprintf(`{"rate_limit":{"primary_window":{"used_percent":1,"limit_window_seconds":%s}}}`, tc.seconds)
		ws, err := Parse(p, []byte(body))
		if err != nil || len(ws) != 1 || ws[0].Name != tc.want {
			t.Errorf("length %s: windows %+v, err %v; want one named %q", tc.seconds, ws, err, tc.want)
		}
	}
	for _, tc := range []struct {
		name, body string
	}{
		{"missing", `{"rate_limit":{"primary_window":{"used_percent":1}}}`},
		{"null", `{"rate_limit":{"primary_window":{"used_percent":1,"limit_window_seconds":null}}}`},
		{"string", `{"rate_limit":{"primary_window":{"used_percent":1,"limit_window_seconds":"18000"}}}`},
		{"0", `{"rate_limit":{"primary_window":{"used_percent":1,"limit_window_seconds":0}}}`},
		{"negative", `{"rate_limit":{"primary_window":{"used_percent":1,"limit_window_seconds":-18000}}}`},
		{"90", `{"rate_limit":{"primary_window":{"used_percent":1,"limit_window_seconds":90}}}`},
		{"too large", `{"rate_limit":{"primary_window":{"used_percent":1,"limit_window_seconds":16888498602639360}}}`},
	} {
		ws, err := Parse(p, []byte(tc.body))
		if err != nil || len(ws) != 1 || ws[0].Name != "5h" {
			t.Errorf("%s length: windows %+v, err %v; want the table name 5h", tc.name, ws, err)
		}
	}
	_, err = Parse(p, []byte(`{"rate_limit":{"primary_window":{"used_percent":1,"limit_window_seconds":1e400}}}`))
	if !errors.Is(err, httpget.ErrShape) || !strings.Contains(err.Error(), "openai usage response is not readable") {
		t.Errorf("1e400 length: err = %v, want the unreadable response error", err)
	}
	for _, tc := range []struct {
		name, body string
		want       []string
	}{
		{"equal lengths", `{"rate_limit":{"primary_window":{"used_percent":1,"limit_window_seconds":18000},"secondary_window":{"used_percent":2,"limit_window_seconds":18000}}}`, []string{"5h", "1wk"}},
		{"length equals another table name", `{"rate_limit":{"primary_window":{"used_percent":1},"secondary_window":{"used_percent":2,"limit_window_seconds":18000}}}`, []string{"5h", "1wk"}},
		{"no collision", `{"rate_limit":{"primary_window":{"used_percent":1,"limit_window_seconds":5184000},"secondary_window":{"used_percent":2}}}`, []string{"2mo", "1wk"}},
	} {
		ws, err := Parse(p, []byte(tc.body))
		if err != nil || !reflect.DeepEqual(names(ws), tc.want) {
			t.Errorf("%s: windows %+v, err %v; want names %q", tc.name, ws, err, tc.want)
		}
	}
	q := p
	q.WindowSeconds = nil
	ws, err = Parse(q, []byte(`{"rate_limit":{"primary_window":{"used_percent":1,"limit_window_seconds":2592000}}}`))
	if err != nil || len(ws) != 1 || ws[0].Name != "5h" {
		t.Errorf("table without window_seconds: windows %+v, err %v; want the table name 5h", ws, err)
	}
}
