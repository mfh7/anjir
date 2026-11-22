package kenari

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

func TestKenariReadSendsBearer(t *testing.T) {
	const body = `{"plan":{"windows":{
		"month":{"used_rp":600,"remaining_rp":400,"resets_at":"2026-03-01T00:00:00Z"},
		"week":{"used_rp":600,"remaining_rp":400,"resets_at":"2026-02-23T04:05:06Z"}}}}`
	var header string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header = r.Header.Get("Authorization")
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()

	windows, err := Read(context.Background(), srv.Client(), srv.URL, "k-test")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if header != "Bearer k-test" {
		t.Errorf("Authorization = %q, want %q", header, "Bearer k-test")
	}
	if len(windows) != 2 {
		t.Fatalf("windows = %d, want 2", len(windows))
	}
	if windows[0].Name != "1mo" || windows[1].Name != "1wk" {
		t.Errorf("names = %q, %q; want 1mo, 1wk", windows[0].Name, windows[1].Name)
	}
	for _, w := range windows {
		if w.UsedPct != 60.0 {
			t.Errorf("%s UsedPct = %v, want 60", w.Name, w.UsedPct)
		}
		if w.RemainingRp != 400 {
			t.Errorf("%s RemainingRp = %d, want 400", w.Name, w.RemainingRp)
		}
	}
	if want := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC); !windows[0].Resets.Equal(want) {
		t.Errorf("1mo Resets = %v, want %v", windows[0].Resets, want)
	}
	if want := time.Date(2026, 2, 23, 4, 5, 6, 0, time.UTC); !windows[1].Resets.Equal(want) {
		t.Errorf("1wk Resets = %v, want %v", windows[1].Resets, want)
	}
}

func TestKenariParseShapes(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"not an object", `[]`, "kenari quota response is not an object"},
		{"empty object", `{}`, "no kenari quota windows in response"},
		{"empty plan", `{"plan":{}}`, "no kenari quota windows in response"},
		{"empty windows", `{"plan":{"windows":{}}}`, "no kenari quota windows in response"},
		{"window is a string", `{"plan":{"windows":{"week":"x"}}}`, "kenari quota window is not an object"},
		{"used missing", `{"plan":{"windows":{"week":{"remaining_rp":1}}}}`, "kenari used_rp is missing"},
		{"used null", `{"plan":{"windows":{"week":{"used_rp":null,"remaining_rp":1}}}}`, "kenari used_rp is missing"},
		{"used bool", `{"plan":{"windows":{"week":{"used_rp":true,"remaining_rp":1}}}}`, "kenari used_rp is missing"},
		{"used string", `{"plan":{"windows":{"week":{"used_rp":"5","remaining_rp":1}}}}`, "kenari used_rp is not a finite number"},
		{"remaining missing", `{"plan":{"windows":{"week":{"used_rp":5}}}}`, "kenari remaining_rp is missing"},
		{"zero denominator", `{"plan":{"windows":{"week":{"used_rp":5,"remaining_rp":-5}}}}`, "kenari quota window has zero denominator"},
		{"bad resets", `{"plan":{"windows":{"week":{"used_rp":5,"remaining_rp":5,"resets_at":"yesterday"}}}}`, "kenari resets_at is not a timestamp"},
		{"key in body", `{"plan":{"windows":{"week":{"used_rp":"k-test"}}}}`, "kenari used_rp is not a finite number"},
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
			if strings.Contains(err.Error(), "k-test") {
				t.Errorf("err = %q leaks the key", err)
			}
		})
	}

	// 57 and 43 make v1's used/(used+remaining)*100 land on 56.99999999999999;
	// multiply first so the percentage is exact.
	windows, err := Parse([]byte(`{"plan":{"windows":{
		"week":{"used_rp":57,"remaining_rp":43},
		"day":{"used_rp":1,"remaining_rp":3,"resets_at":""}}}}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(windows) != 2 {
		t.Fatalf("windows = %d, want 2", len(windows))
	}
	if windows[0].Name != "day" {
		t.Errorf("first name = %q, want day", windows[0].Name)
	}
	if windows[0].Resets != (time.Time{}) {
		t.Errorf("empty resets_at = %v, want zero time", windows[0].Resets)
	}
	if windows[1].Name != "1wk" {
		t.Errorf("second name = %q, want 1wk", windows[1].Name)
	}
	if windows[1].UsedPct != 57 {
		t.Errorf("UsedPct = %v, want exactly 57", windows[1].UsedPct)
	}
	if windows[1].RemainingRp != 43 {
		t.Errorf("RemainingRp = %d, want 43", windows[1].RemainingRp)
	}

	// A JSON syntax error is the decoder's own, so a reader can still tell it
	// apart from a wrong shape.
	_, err = Parse([]byte(`{"plan":`))
	var se *json.SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("syntax err = %v (%T), want *json.SyntaxError", err, err)
	}
}

func TestKenariReadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	_, err := Read(context.Background(), srv.Client(), srv.URL, "k-test")
	var se *httpget.StatusError
	if !errors.As(err, &se) || se.Code != http.StatusUnauthorized {
		t.Fatalf("err = %v, want *httpget.StatusError 401", err)
	}
	if strings.Contains(err.Error(), "k-test") {
		t.Errorf("err = %q leaks the key", err)
	}
}
