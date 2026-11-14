package herdr

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// withUnderTest runs the test with the guard's answer forced, and restores it.
// The production line is the same in both modes; only the answer differs.
func withUnderTest(t *testing.T, answer bool) {
	t.Helper()
	old := underTest
	underTest = func() bool { return answer }
	t.Cleanup(func() { underTest = old })
}

// A test binary must never exec the herdr CLI: the real runner refuses with the
// documented error, whatever its binary is.
func TestCLIRunnerRefusesUnderTest(t *testing.T) {
	withUnderTest(t, true)
	r := NewRunner("sh")
	_, err := r.Run(context.Background(), "-c", "echo should not run")
	if !errors.Is(err, errRealHerdr) {
		t.Fatalf("Run error = %v, want the real-herdr refusal", err)
	}
	if got := err.Error(); got != "herdr: refusing to use the real herdr inside a test binary (use a fake runner)" {
		t.Fatalf("refusal = %q, want the documented text", got)
	}
}

// A child process a test started is not a test binary, so it marks itself with
// ANJIR_UNDER_TEST=1; the guard must honour that too, or a child that forgot
// its fake environment reaches the real herdr.
func TestCLIRunnerRefusesAChildMarkedUnderTest(t *testing.T) {
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "1")
	if _, err := NewRunner("sh").Run(context.Background(), "-c", "echo no"); !errors.Is(err, errRealHerdr) {
		t.Fatalf("Run error = %v, want the refusal for a marked child", err)
	}
}

// The production path is the same code: with the guard off, the real runner
// still execs its binary. This is the fake a test injects, here /bin/sh.
func TestCLIRunnerAllowsWhenNotUnderTest(t *testing.T) {
	needShell(t)
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "")
	out, err := NewRunner("sh").Run(context.Background(), "-c", "echo production path")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if strings.TrimSpace(out) != "production path" {
		t.Fatalf("out = %q, want the command's output", out)
	}
}

// The events client must not dial the real socket inside a test binary either.
func TestEventsDialRefusesUnderTest(t *testing.T) {
	withUnderTest(t, true)

	c := New(&fakeRunner{})
	c.Socket = filepath.Join(t.TempDir(), "herdr.sock")
	if _, err := c.dial(context.Background()); !errors.Is(err, errRealHerdr) {
		t.Fatalf("dial error = %v, want the real-herdr refusal", err)
	}
}

// The production dial path still works: with the guard off, the client dials a
// unix socket, here a listener the test opened in its own temp directory.
func TestEventsDialAllowsWhenNotUnderTest(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix sockets are not available on windows")
	}
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "")

	sock := filepath.Join(shortTempDir(t), "h.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			conn.Close()
		}
	}()

	c := New(&fakeRunner{})
	c.Socket = sock
	conn, err := c.dial(context.Background())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	conn.Close()
}

// shortTempDir returns a temp directory with a short path: a unix socket path
// is limited to about 100 bytes and t.TempDir embeds the test's name.
func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp(os.TempDir(), "hg")
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}
