package chatgpt

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
)

// usageBody lists the 1wk window before the 5h one, so a parse that follows the
// body order would fail the order check.
const usageBody = `{"plan_type":"plus","rate_limit":{` +
	`"secondary_window":{"used_percent":70.5,"limit_window_seconds":604800,"reset_at":1796083200},` +
	`"primary_window":{"used_percent":40,"limit_window_seconds":18000,"reset_at":1796083200}}}`

func TestChatGPTReadSendsBearerAndAccount(t *testing.T) {
	var mu sync.Mutex
	var auth []string
	var accounts [][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		mu.Lock()
		auth = append(auth, r.Header.Get("Authorization"))
		accounts = append(accounts, r.Header.Values("ChatGPT-Account-Id"))
		mu.Unlock()
		w.Write([]byte(usageBody))
	}))
	defer srv.Close()

	windows, err := Read(context.Background(), srv.Client(), srv.URL, "o-test", "acct-test")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(windows) != 2 {
		t.Fatalf("windows = %d, want 2", len(windows))
	}
	if w := windows[0]; w.Name != "5h" || w.UsedPct != 40 {
		t.Errorf("first window = %+v, want 5h 40", w)
	}
	if w := windows[1]; w.Name != "1wk" || w.UsedPct != 70.5 {
		t.Errorf("second window = %+v, want 1wk 70.5", w)
	}
	if want := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC); !windows[0].Resets.Equal(want) {
		t.Errorf("5h Resets = %v, want %v", windows[0].Resets, want)
	}

	// No account id means no account header at all.
	if _, err := Read(context.Background(), srv.Client(), srv.URL, "o-test", ""); err != nil {
		t.Fatalf("Read without account id: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(auth) != 2 {
		t.Fatalf("requests = %d, want 2", len(auth))
	}
	if auth[0] != "Bearer o-test" || auth[1] != "Bearer o-test" {
		t.Errorf("Authorization = %q, want the bearer token", auth)
	}
	if len(accounts[0]) != 1 || accounts[0][0] != "acct-test" {
		t.Errorf("ChatGPT-Account-Id = %q, want acct-test", accounts[0])
	}
	if len(accounts[1]) != 0 {
		t.Errorf("ChatGPT-Account-Id = %q without an account id, want none", accounts[1])
	}
}

func TestChatGPTParseShapes(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"not an object", `[]`, "codex usage response is not an object"},
		{"empty object", `{}`, "no rate_limit windows in codex usage response"},
		{"null rate_limit", `{"rate_limit":null}`, "no rate_limit windows in codex usage response"},
		{"array rate_limit", `{"rate_limit":[]}`, "no rate_limit windows in codex usage response"},
		{"empty rate_limit", `{"rate_limit":{}}`, "no rate_limit windows in codex usage response"},
		{"unknown window", `{"rate_limit":{"tertiary_window":{}}}`, "no rate_limit windows in codex usage response"},
		{"null window", `{"rate_limit":{"primary_window":null}}`, "codex usage window is not an object"},
		{"number window", `{"rate_limit":{"primary_window":5}}`, "codex usage window is not an object"},
		{"string window", `{"rate_limit":{"primary_window":"x"}}`, "codex usage window is not an object"},
		{"used_percent missing", `{"rate_limit":{"primary_window":{"reset_at":1}}}`, "codex used_percent is missing"},
		{"used_percent null", `{"rate_limit":{"primary_window":{"used_percent":null}}}`, "codex used_percent is missing"},
		{"used_percent bool", `{"rate_limit":{"primary_window":{"used_percent":true}}}`, "codex used_percent is missing"},
		{"used_percent string", `{"rate_limit":{"primary_window":{"used_percent":"40"}}}`, "codex used_percent is not a finite number"},
		{"reset far future", `{"rate_limit":{"primary_window":{"used_percent":1,"reset_at":1e300}}}`, "timestamp is not representable"},
		{"reset far past", `{"rate_limit":{"primary_window":{"used_percent":1,"reset_at":-1e300}}}`, "timestamp is not representable"},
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

	// A reset_at that is not a number means no reset time, not a parse
	// failure, and a lone secondary window is still a reading.
	for _, c := range []struct{ name, body string }{
		{"reset is a string", `{"rate_limit":{"primary_window":{"used_percent":1,"reset_at":"x"}}}`},
		{"reset is null", `{"rate_limit":{"primary_window":{"used_percent":1,"reset_at":null}}}`},
		{"reset absent", `{"rate_limit":{"primary_window":{"used_percent":1}}}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			windows, err := Parse([]byte(c.body))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if windows[0].Resets != (time.Time{}) {
				t.Errorf("Resets = %v, want zero time", windows[0].Resets)
			}
		})
	}

	windows, err := Parse([]byte(`{"rate_limit":{"secondary_window":{"used_percent":5}}}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(windows) != 1 || windows[0].Name != "1wk" || windows[0].UsedPct != 5 {
		t.Errorf("windows = %+v, want one 1wk 5", windows)
	}
}

func TestChatGPTParseSyntaxError(t *testing.T) {
	_, err := Parse([]byte(`{`))
	var se *json.SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("err = %v (%T), want *json.SyntaxError", err, err)
	}
}

func TestChatGPTReadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	_, err := Read(context.Background(), srv.Client(), srv.URL, "o-test", "acct-test")
	var se *httpget.StatusError
	if !errors.As(err, &se) || se.Code != http.StatusUnauthorized {
		t.Fatalf("err = %v, want *httpget.StatusError 401", err)
	}
	for _, value := range []string{"o-test", "acct-test"} {
		if strings.Contains(err.Error(), value) {
			t.Errorf("err = %q leaks %q", err, value)
		}
	}
}
