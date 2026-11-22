package quota

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
)

func TestReasonVocabulary(t *testing.T) {
	jerr := json.Unmarshal([]byte("{"), new(any))
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"status", &httpget.StatusError{Code: 401}, "HTTP 401"},
		{"wrapped status", fmt.Errorf("zai via pi: %w", &httpget.StatusError{Code: 503}), "HTTP 503"},
		{"deadline", context.DeadlineExceeded, "timeout"},
		{"url timeout", &url.Error{Op: "Get", URL: "http://x", Err: context.DeadlineExceeded}, "timeout"},
		{"url other", &url.Error{Op: "Get", URL: "http://x", Err: errors.New("refused")}, "network"},
		{"no key", ErrNoKey, "no-key"},
		{"expired", errf(ErrLoginExpired, nil, "x"), "login-expired"},
		{"api key", ErrAPIKey, "api-key"},
		{"no reader", ErrNoReader, "no-reader"},
		{"not exist", fmt.Errorf("open: %w", fs.ErrNotExist), "config"},
		{"permission", fs.ErrPermission, "config"},
		{"syntax", jerr, "parse"},
		{"shape", fmt.Errorf("kenari quota window: %w", httpget.ErrShape), "parse"},
		{"plain", errors.New("token abc123 leaked?"), "error"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Reason(c.err)
			if got != c.want {
				t.Errorf("Reason = %q, want %q", got, c.want)
			}
			if strings.Contains(got, "abc123") || strings.Contains(got, "refused") {
				t.Errorf("reason leaks error text: %q", got)
			}
		})
	}
}

func TestReasonHTTPGetErrors(t *testing.T) {
	const value = "s3cret-value-9"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "http://example.invalid/%"+value)
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	_, err := httpget.Get(context.Background(), nil, srv.URL, "X-Key", value)
	if err == nil {
		t.Fatal("Get succeeded, want an error")
	}
	if got := Reason(err); got != "network" {
		t.Errorf("Reason(redirect error) = %q, want network", got)
	}

	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = httpget.Get(ctx, nil, slow.URL, "X-Key", value)
	if err == nil {
		t.Fatal("Get succeeded, want a timeout")
	}
	if got := Reason(err); got != "timeout" {
		t.Errorf("Reason(deadline error) = %q, want timeout", got)
	}
}
