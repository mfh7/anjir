package httpget

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestGetSendsOneHeader(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") != "secret" {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		w.Write([]byte("body"))
	}))
	defer srv.Close()
	got, err := Get(context.Background(), nil, srv.URL, "X-Key", "secret")
	if err != nil || string(got) != "body" {
		t.Fatalf("Get = %q, %v", got, err)
	}
}

func TestGetHeadersSendsEach(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer t-test" {
			t.Errorf("Authorization = %q, want the bearer token", got)
		}
		if got := r.Header.Get("ChatGPT-Account-Id"); got != "a-test" {
			t.Errorf("ChatGPT-Account-Id = %q, want the account id", got)
		}
		w.Write([]byte("body"))
	}))
	defer srv.Close()
	got, err := GetHeaders(context.Background(), nil, srv.URL, map[string]string{
		"Authorization":      "Bearer t-test",
		"ChatGPT-Account-Id": "a-test",
	})
	if err != nil || string(got) != "body" {
		t.Fatalf("GetHeaders = %q, %v", got, err)
	}
}

func TestGetHeadersHidesValues(t *testing.T) {
	headers := map[string]string{"Authorization": "Bearer t-test", "ChatGPT-Account-Id": "a-test"}
	check := func(t *testing.T, err error) {
		t.Helper()
		for _, value := range []string{"t-test", "a-test"} {
			if strings.Contains(err.Error(), value) {
				t.Errorf("error text %q leaks the header value %q", err, value)
			}
		}
	}

	t.Run("redirect", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "http://example.invalid/next")
			w.WriteHeader(http.StatusFound)
		}))
		defer srv.Close()
		_, err := GetHeaders(context.Background(), nil, srv.URL, headers)
		var se *StatusError
		if !errors.As(err, &se) || se.Code != http.StatusFound {
			t.Fatalf("err = %v, want *StatusError 302", err)
		}
		check(t, err)
	})

	t.Run("closed server", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		closed := srv.URL
		srv.Close()
		_, err := GetHeaders(context.Background(), nil, closed, headers)
		var ue *url.Error
		if !errors.As(err, &ue) {
			t.Fatalf("err = %v (%T), want *url.Error", err, err)
		}
		check(t, err)
	})
}

func TestGetStatusError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	_, err := Get(context.Background(), nil, srv.URL, "Authorization", "Bearer s3cret")
	var se *StatusError
	if !errors.As(err, &se) || se.Code != 401 {
		t.Fatalf("err = %v, want *StatusError 401", err)
	}
	if err.Error() != "HTTP 401" || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("error text %q", err)
	}
}

func TestGetBodyCap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("x", maxBody+1)))
	}))
	defer srv.Close()
	_, err := Get(context.Background(), nil, srv.URL, "X", "v")
	if err == nil || err.Error() != "response over 1 MiB" {
		t.Fatalf("err = %v", err)
	}
}

func TestGetRedirectIsStatusError(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/" {
			w.Write([]byte("second request"))
			return
		}
		http.Redirect(w, r, "/next", http.StatusFound)
	}))
	defer srv.Close()

	check := func(t *testing.T, c *http.Client) {
		t.Helper()
		calls = 0
		_, err := Get(context.Background(), c, srv.URL, "X", "v")
		var se *StatusError
		if !errors.As(err, &se) || se.Code != http.StatusFound {
			t.Fatalf("err = %v, want *StatusError 302", err)
		}
		if err.Error() != "HTTP 302" {
			t.Errorf("error text %q", err)
		}
		if calls != 1 {
			t.Errorf("server calls = %d, want 1", calls)
		}
	}

	t.Run("nil client", func(t *testing.T) { check(t, nil) })
	t.Run("caller client", func(t *testing.T) {
		c := &http.Client{}
		check(t, c)
		if c.CheckRedirect != nil {
			t.Error("caller client was mutated")
		}
	})
}

func TestGetErrorHidesHeaderValue(t *testing.T) {
	const value = "s3cret-value-9"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "http://example.invalid/%"+value)
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	_, err := Get(context.Background(), nil, srv.URL, "X-Key", value)
	if err == nil {
		t.Fatal("Get succeeded, want an error")
	}
	if strings.Contains(err.Error(), value) {
		t.Errorf("error text %q leaks the header value", err)
	}
	if strings.Contains(err.Error(), "Location") {
		t.Errorf("error text %q leaks the Location header", err)
	}
	var ue *url.Error
	if !errors.As(err, &ue) {
		t.Fatalf("err = %v (%T), want *url.Error", err, err)
	}
}

func TestErrShapeIsDistinct(t *testing.T) {
	wrapped := fmt.Errorf("kenari used_rp is missing: %w", ErrShape)
	if !errors.Is(wrapped, ErrShape) {
		t.Fatalf("errors.Is(%v, ErrShape) = false", wrapped)
	}
	var se *StatusError
	if errors.As(ErrShape, &se) {
		t.Errorf("ErrShape is a *StatusError")
	}
	if errors.As(wrapped, &se) {
		t.Errorf("wrapped ErrShape is a *StatusError")
	}
}

func TestGetContextTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := Get(ctx, nil, srv.URL, "X", "v")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want DeadlineExceeded", err)
	}
}
