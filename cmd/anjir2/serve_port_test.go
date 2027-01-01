package main

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/api"
)

// TestServePortInUseIsOneLine: a port another listener holds makes serve return
// the one port-in-use line, with the port tried (N) and the next one (N+1).
// The test binds port 0 itself; no fixed port is used.
func TestServePortInUseIsOneLine(t *testing.T) {
	repo := initRepo(t)
	t.Chdir(repo)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	n := ln.Addr().(*net.TCPAddr).Port

	err = cmdServe(context.Background(), []string{"--port", strconv.Itoa(n)})
	if err == nil {
		t.Fatal("cmdServe on a taken port returned nil, want the port-in-use error")
	}
	want := fmt.Sprintf("port %d is in use (another anjir2 serve?); use --port %d, or --port 0 for a free one", n, n+1)
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
	if strings.Contains(err.Error(), "\n") {
		t.Fatalf("error %q has a second line", err.Error())
	}
}

// TestPortInUseAt65535UsesPreviousPort: at 65535 the suggestion is 65534, since
// 65536 is not a port. Only the formatting is tested; 65535 is not bound.
func TestPortInUseAt65535UsesPreviousPort(t *testing.T) {
	want := "port 65535 is in use (another anjir2 serve?); use --port 65534, or --port 0 for a free one"
	if got := portInUseError(65535).Error(); got != want {
		t.Fatalf("portInUseError(65535) = %q, want %q", got, want)
	}
}

// TestListenErrorOtherErrorsKeepTheirText: an error that is not address-in-use
// passes through listenError unchanged, here api.Listen's range refusal.
func TestListenErrorOtherErrorsKeepTheirText(t *testing.T) {
	s := &api.Server{Repo: t.TempDir()}
	_, err := s.Listen(65536)
	if err == nil {
		t.Fatal("Listen(65536) succeeded, want the range refusal")
	}
	got := listenError(65536, err)
	if got != err {
		t.Fatalf("listenError = %q, want the error unchanged: %q", got, err)
	}
	if !strings.Contains(got.Error(), "outside 0..65535") {
		t.Fatalf("error = %q, want the range refusal text", got)
	}
}

// TestListenErrorDetectsWrappedAddrInUse: the detection works through the
// wrapping api.Listen adds, so addrInUse must see EADDRINUSE from a real bind.
func TestListenErrorDetectsWrappedAddrInUse(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	s := &api.Server{Repo: t.TempDir()}
	_, err = s.Listen(port)
	if err == nil {
		t.Fatal("Listen on a taken port succeeded, want an error")
	}
	if !addrInUse(err) {
		t.Fatalf("addrInUse(%v) = false, want true", err)
	}
}

// TestAddrInUse: both the Unix errno and the Winsock 10048 value count as
// address in use, even wrapped, and any other error does not.
func TestAddrInUse(t *testing.T) {
	for _, errno := range []syscall.Errno{syscall.EADDRINUSE, 10048} {
		wrapped := fmt.Errorf("api: listen: %w", errno)
		if !addrInUse(wrapped) {
			t.Errorf("addrInUse(%v) = false, want true", wrapped)
		}
	}
	other := fmt.Errorf("api: listen: %w", syscall.EACCES)
	if addrInUse(other) {
		t.Errorf("addrInUse(%v) = true, want false", other)
	}
}
