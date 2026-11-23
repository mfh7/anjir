package claude

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
)

// usageBody lists the 1wk window before the 5h one, so a parse that follows the
// body order would fail the order check.
const usageBody = `{"seven_day":{"utilization":35.5,"resets_at":"2026-12-03T10:00:00Z"},` +
	`"five_hour":{"utilization":9.0,"resets_at":"2026-12-01T00:00:00.581253+00:00"},` +
	`"seven_day_opus":null,"extra_usage":{"is_enabled":false}}`

func TestClaudeReadSendsBearer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		// One header, the bearer token, and nothing else (v1 sends one).
		if got := r.Header.Values("Authorization"); len(got) != 1 || got[0] != "Bearer a-test" {
			t.Errorf("Authorization = %q, want one bearer token", got)
		}
		w.Write([]byte(usageBody))
	}))
	defer srv.Close()

	windows, err := Read(context.Background(), srv.Client(), srv.URL, "a-test")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(windows) != 2 {
		t.Fatalf("windows = %+v, want 2", windows)
	}
	if w := windows[0]; w.Name != "5h" || w.UsedPct != 9.0 {
		t.Errorf("first window = %+v, want 5h 9", w)
	}
	if want := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC); !windows[0].Resets.Equal(want) {
		t.Errorf("5h Resets = %v, want %v (fraction dropped)", windows[0].Resets, want)
	}
	if w := windows[1]; w.Name != "1wk" || w.UsedPct != 35.5 {
		t.Errorf("second window = %+v, want 1wk 35.5", w)
	}
	if want := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC); !windows[1].Resets.Equal(want) {
		t.Errorf("1wk Resets = %v, want %v", windows[1].Resets, want)
	}
}

func TestClaudeParseShapes(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"array", `[]`, "claude usage returned no object"},
		{"string", `"x"`, "claude usage returned no object"},
		{"number", `5`, "claude usage returned no object"},
		{"null", `null`, "claude usage returned no object"},
		{"empty object", `{}`, "no claude usage windows"},
		{"unknown key", `{"seven_day_opus":{"utilization":5}}`, "no claude usage windows"},
		{"null window", `{"five_hour":null}`, "claude usage window is not an object"},
		{"number window", `{"five_hour":5}`, "claude usage window is not an object"},
		{"string window", `{"five_hour":"x"}`, "claude usage window is not an object"},
		{"array window", `{"five_hour":[]}`, "claude usage window is not an object"},
		{"utilization absent", `{"five_hour":{"resets_at":null}}`, "claude utilization is missing"},
		{"utilization null", `{"five_hour":{"utilization":null}}`, "claude utilization is missing"},
		{"utilization bool", `{"five_hour":{"utilization":true}}`, "claude utilization is missing"},
		{"utilization string", `{"five_hour":{"utilization":"40"}}`, "claude utilization is not a finite number"},
		{"utilization object", `{"five_hour":{"utilization":{}}}`, "claude utilization is not a finite number"},
		{"resets_at string", `{"five_hour":{"utilization":1,"resets_at":"x"}}`, "claude resets_at is not a timestamp"},
		{"resets_at number", `{"five_hour":{"utilization":1,"resets_at":5}}`, "claude resets_at is not a timestamp"},
		{"resets_at tiny positive", `{"five_hour":{"utilization":1,"resets_at":1e-999}}`, "claude resets_at is not a timestamp"},
		{"resets_at tiny negative", `{"five_hour":{"utilization":1,"resets_at":-1e-999}}`, "claude resets_at is not a timestamp"},
		{"resets_at bool", `{"five_hour":{"utilization":1,"resets_at":true}}`, "claude resets_at is not a timestamp"},
		{"resets_at object", `{"five_hour":{"utilization":1,"resets_at":{}}}`, "claude resets_at is not a timestamp"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(c.body))
			if !errors.Is(err, httpget.ErrShape) {
				t.Fatalf("err = %v, want ErrShape", err)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %q, want it to hold %q", err, c.want)
			}
		})
	}

	// A falsy resets_at means no reset time, not a parse failure (v1 skips it).
	for _, c := range []struct{ name, body string }{
		{"utilization zero", `{"five_hour":{"utilization":0}}`},
		{"resets_at absent", `{"five_hour":{"utilization":1}}`},
		{"resets_at null", `{"five_hour":{"utilization":1,"resets_at":null}}`},
		{"resets_at empty string", `{"five_hour":{"utilization":1,"resets_at":""}}`},
		{"resets_at false", `{"five_hour":{"utilization":1,"resets_at":false}}`},
		{"resets_at zero", `{"five_hour":{"utilization":1,"resets_at":0}}`},
		{"resets_at zero float", `{"five_hour":{"utilization":1,"resets_at":-0.0}}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			windows, err := Parse([]byte(c.body))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if len(windows) != 1 || windows[0].Name != "5h" {
				t.Fatalf("windows = %+v, want one 5h", windows)
			}
			if windows[0].Resets != (time.Time{}) {
				t.Errorf("Resets = %v, want zero time", windows[0].Resets)
			}
		})
	}

	// A zero utilization is a reading, not a missing one.
	windows, err := Parse([]byte(`{"five_hour":{"utilization":0}}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(windows) != 1 || windows[0].UsedPct != 0 {
		t.Errorf("windows = %+v, want one window at 0", windows)
	}

	// An offset form still reads as the same UTC instant.
	windows, err = Parse([]byte(`{"five_hour":{"utilization":1,"resets_at":"2026-12-01T07:00:00+07:00"}}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if want := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC); !windows[0].Resets.Equal(want) {
		t.Errorf("Resets = %v, want %v", windows[0].Resets, want)
	}

	// A lone seven_day window is still a reading, named 1wk.
	windows, err = Parse([]byte(`{"seven_day":{"utilization":5}}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(windows) != 1 || windows[0].Name != "1wk" || windows[0].UsedPct != 5 {
		t.Errorf("windows = %+v, want one 1wk 5", windows)
	}
}

func TestClaudeParseSyntaxError(t *testing.T) {
	_, err := Parse([]byte(`{`))
	var se *json.SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("err = %v (%T), want *json.SyntaxError", err, err)
	}
	if errors.Is(err, httpget.ErrShape) {
		t.Errorf("err = %v, want no ErrShape", err)
	}
}

func TestClaudeReadStatus(t *testing.T) {
	cases := []struct {
		name   string
		status int
		header map[string]string
	}{
		{"unauthorized", http.StatusUnauthorized, nil},
		{"rate limited", http.StatusTooManyRequests, map[string]string{"Retry-After": "30"}},
		{"redirect", http.StatusFound, map[string]string{"Location": "https://example.invalid/elsewhere"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := r.Header.Get("Authorization"); got != "Bearer a-test" {
					t.Errorf("Authorization = %q, want the bearer token", got)
				}
				for name, value := range c.header {
					w.Header().Set(name, value)
				}
				w.WriteHeader(c.status)
			}))
			defer srv.Close()

			_, err := Read(context.Background(), srv.Client(), srv.URL, "a-test")
			var se *httpget.StatusError
			if !errors.As(err, &se) || se.Code != c.status {
				t.Fatalf("err = %v, want *httpget.StatusError %d", err, c.status)
			}
			if strings.Contains(err.Error(), "a-test") {
				t.Errorf("err = %q leaks the token", err)
			}
		})
	}
}
