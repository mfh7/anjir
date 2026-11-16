package api

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// fakeListener is a net.Listener with an address of the test's choosing.
type fakeListener struct {
	addr net.Addr
}

func (f fakeListener) Accept() (net.Conn, error) { return nil, errors.New("not implemented") }
func (f fakeListener) Close() error              { return nil }
func (f fakeListener) Addr() net.Addr            { return f.addr }

func TestListenLoopback(t *testing.T) {
	s := &Server{Repo: t.TempDir(), Version: "v-test"}
	ln, err := s.Listen(0)
	if err != nil {
		t.Fatalf("Listen(0): %v", err)
	}
	defer ln.Close()
	host, _, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("address %q: %v", ln.Addr(), err)
	}
	if host != "127.0.0.1" {
		t.Fatalf("host = %q, want 127.0.0.1", host)
	}
}

func TestListenBadPort(t *testing.T) {
	s := &Server{Repo: t.TempDir()}
	for _, port := range []int{-1, 65536} {
		ln, err := s.Listen(port)
		if err == nil {
			ln.Close()
			t.Fatalf("Listen(%d) succeeded, want an error", port)
		}
		if !strings.Contains(err.Error(), "outside 0..65535") {
			t.Fatalf("Listen(%d) = %v, want the range refusal", port, err)
		}
	}
}

func TestServeRefusesNonLoopback(t *testing.T) {
	s := &Server{Repo: t.TempDir()}
	ln := fakeListener{addr: &net.TCPAddr{IP: net.ParseIP("10.0.0.1"), Port: 8080}}
	err := s.Serve(context.Background(), ln)
	if err == nil {
		t.Fatal("Serve on a non-loopback listener returned nil, want an error")
	}
	if !strings.Contains(err.Error(), "non-loopback") {
		t.Fatalf("Serve = %v, want the loopback refusal", err)
	}
}

func TestServeGracefulShutdown(t *testing.T) {
	s, _ := seed(t, 1, 0)
	ln, err := s.Listen(0)
	if err != nil {
		t.Fatalf("Listen(0): %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, ln) }()

	url := "http://" + ln.Addr().String() + "/v1/health"
	client := &http.Client{Timeout: 5 * time.Second}
	var resp *http.Response
	for i := 0; i < 20; i++ {
		resp, err = client.Get(url)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		cancel()
		t.Fatalf("GET %s: %v", url, err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		cancel()
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		cancel()
		t.Fatalf("status = %d: %s", resp.StatusCode, body)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve returned %v, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not return after cancel")
	}
}
