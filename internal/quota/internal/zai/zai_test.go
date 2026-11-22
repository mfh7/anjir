package zai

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

func TestZaiReadSendsBareKey(t *testing.T) {
	const body = `{"data":{"level":"pro","limits":[
		{"type":"TOKENS_LIMIT","unit":3,"number":5,"usage":2000,"currentValue":1935,
		 "remaining":65,"percentage":96,"nextResetTime":1767225600000},
		{"type":"TOKENS_LIMIT","unit":6,"number":1,"usage":5000,"currentValue":100},
		{"type":"TOKENS_LIMIT","unit":9,"number":2,"usage":10,"currentValue":1},
		{"type":"TOKENS_LIMIT","unit":null,"number":2,"usage":10,"currentValue":1}
	]}}`
	var header string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header = r.Header.Get("Authorization")
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()

	windows, err := Read(context.Background(), srv.Client(), srv.URL, "z-test")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if header != "z-test" {
		t.Errorf("Authorization = %q, want the bare key", header)
	}
	if len(windows) != 4 {
		t.Fatalf("windows = %d, want 4", len(windows))
	}
	if w := windows[0]; w.Name != "5h" || w.Used != 1935 || w.Limit != 2000 {
		t.Errorf("first window = %+v, want 5h 1935/2000", w)
	}
	if want := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC); !windows[0].Resets.Equal(want) {
		t.Errorf("5h Resets = %v, want %v", windows[0].Resets, want)
	}
	if w := windows[1]; w.Name != "1wk" || w.Used != 100 || w.Limit != 5000 {
		t.Errorf("second window = %+v, want 1wk 100/5000", w)
	}
	if windows[1].Resets != (time.Time{}) {
		t.Errorf("no nextResetTime = %v, want zero time", windows[1].Resets)
	}
	if w := windows[2]; w.Name != "u9x2" {
		t.Errorf("third window name = %q, want u9x2", w.Name)
	}
	// A null unit is not an integer, so it keeps its raw JSON text instead of
	// becoming the zero unit.
	if w := windows[3]; w.Name != "unullx2" {
		t.Errorf("fourth window name = %q, want unullx2", w.Name)
	}
}

func TestZaiParseShapes(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"not an object", `[]`, "zai quota response is not an object"},
		{"empty object", `{}`, "no zai quota limits in response"},
		{"empty data", `{"data":{}}`, "no zai quota limits in response"},
		{"empty limits", `{"data":{"limits":[]}}`, "no zai quota limits in response"},
		{"limit is a number", `{"data":{"limits":[1]}}`, "zai quota limit is not an object"},
		{"currentValue missing", `{"data":{"limits":[{"usage":1}]}}`, "zai window measurement is missing"},
		{"currentValue null", `{"data":{"limits":[{"currentValue":null,"usage":1}]}}`, "zai window measurement is missing"},
		{"currentValue bool", `{"data":{"limits":[{"currentValue":true,"usage":1}]}}`, "zai window measurement is missing"},
		{"currentValue string", `{"data":{"limits":[{"currentValue":"1","usage":1}]}}`, "zai window measurement is not a finite number"},
		{"usage missing", `{"data":{"limits":[{"currentValue":1}]}}`, "zai window measurement is missing"},
		{"key in body", `{"data":{"limits":[{"currentValue":"z-test","usage":1}]}}`, "zai window measurement is not a finite number"},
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
			if strings.Contains(err.Error(), "z-test") {
				t.Errorf("err = %q leaks the key", err)
			}
		})
	}

	// A nextResetTime that is not a number means no reset time, not a
	// parse failure.
	windows, err := Parse([]byte(`{"data":{"limits":[{"currentValue":1,"usage":2,"nextResetTime":"x"}]}}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if windows[0].Resets != (time.Time{}) {
		t.Errorf("Resets = %v, want zero time", windows[0].Resets)
	}
}

func TestZaiParseSyntaxError(t *testing.T) {
	_, err := Parse([]byte(`{"data":`))
	var se *json.SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("err = %v (%T), want *json.SyntaxError", err, err)
	}
}

func TestZaiReadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()
	_, err := Read(context.Background(), srv.Client(), srv.URL, "z-test")
	var se *httpget.StatusError
	if !errors.As(err, &se) || se.Code != http.StatusForbidden {
		t.Fatalf("err = %v, want *httpget.StatusError 403", err)
	}
	if strings.Contains(err.Error(), "z-test") {
		t.Errorf("err = %q leaks the key", err)
	}
}
