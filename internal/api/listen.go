package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Listen listens on 127.0.0.1 only. The host is not a parameter: the API is
// never reachable from another interface. Port 0 picks a free port.
func (s *Server) Listen(port int) (net.Listener, error) {
	if port < 0 || port > 65535 {
		return nil, fmt.Errorf("api: port %d outside 0..65535", port)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil, fmt.Errorf("api: listen: %w", err)
	}
	return ln, nil
}

// Serve serves the API on ln until ctx is cancelled, then shuts down
// gracefully within five seconds and returns nil. A listener that is not on a
// loopback address is refused: Listen already binds loopback only, and this
// check keeps a listener from elsewhere out too.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	if err := loopbackAddr(ln.Addr()); err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutCtx); err != nil {
			return fmt.Errorf("api: shutdown: %w", err)
		}
		if err := <-errc; err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

// loopbackHost reports whether a Host header names the loopback interface,
// with or without a port. Anything else is refused, so a page on another
// origin cannot reach the API through DNS rebinding.
func loopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	switch host {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return false
}

// loopbackAddr reports whether a listener address is a loopback address.
func loopbackAddr(addr net.Addr) error {
	if addr == nil {
		return errors.New("api: listener has no address")
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return fmt.Errorf("api: listener address %q: %w", addr, err)
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("api: refusing to serve on non-loopback address %q", addr)
	}
	return nil
}
