package herdr

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

func needShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not on PATH")
	}
}

// fakeShellRunnerForTest switches the guard's answer so the CLI runner's own
// process handling (stdout, stderr, cancel) can be exercised against /bin/sh,
// a fake runner, not herdr. No test in this package builds a runner for the
// herdr binary: TestCLIRunnerRefusesUnderTest proves the refusal, and a live
// herdr has no test at all.
func fakeShellRunnerForTest(t *testing.T) {
	t.Helper()
	old := underTest
	underTest = func() bool { return false }
	t.Cleanup(func() { underTest = old })
}

func TestCLIRunnerReturnsStdout(t *testing.T) {
	needShell(t)
	fakeShellRunnerForTest(t)
	r := NewRunner("sh")
	out, err := r.Run(context.Background(), "-c", "echo hello; echo noise >&2")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out != "hello\n" {
		t.Fatalf("out = %q, want hello\\n", out)
	}
}

func TestCLIRunnerStderrInError(t *testing.T) {
	fakeShellRunnerForTest(t)
	needShell(t)
	r := NewRunner("sh")
	out, err := r.Run(context.Background(), "-c", "echo out; echo boom: pane_not_found >&2; exit 3")
	if err == nil {
		t.Fatal("err = nil, want the binary's stderr")
	}
	if !strings.Contains(err.Error(), "boom: pane_not_found") {
		t.Fatalf("err = %v, want stderr in the message", err)
	}
	if out != "out\n" {
		t.Fatalf("out = %q, want stdout returned even on failure", out)
	}
}

func TestCLIRunnerMissingBinary(t *testing.T) {
	fakeShellRunnerForTest(t)
	r := NewRunner("anjir2-no-such-binary-xyz")
	if _, err := r.Run(context.Background(), "--version"); err == nil {
		t.Fatal("err = nil, want exec error for a missing binary")
	}
}

func TestNewRunnerExplicitBin(t *testing.T) {
	if got := NewRunner("/opt/other").bin; got != "/opt/other" {
		t.Fatalf("bin = %q, want /opt/other", got)
	}
}

func TestClipShortensAndEllipsizes(t *testing.T) {
	long := strings.Repeat("x", 600)
	got := clip(long, 500)
	if len([]rune(got)) != 501 || !strings.HasSuffix(got, "…") {
		t.Fatalf("clip length=%d, want 501 with an ellipsis", len([]rune(got)))
	}
	if clip("short", 500) != "short" {
		t.Fatal("clip changed a short string")
	}
}

func TestCLIRunnerClipsLongStderr(t *testing.T) {
	fakeShellRunnerForTest(t)
	needShell(t)
	r := NewRunner("sh")
	_, err := r.Run(context.Background(), "-c", "echo out; { i=0; while [ $i -lt 400 ]; do echo aaaaaaaaaa >&2; i=$((i+1)); done; } ; exit 3")
	if err == nil {
		t.Fatal("err = nil, want the binary's stderr")
	}
	if strings.Count(err.Error(), "a") > 600 {
		t.Fatalf("error not clipped: %d a runes", strings.Count(err.Error(), "a"))
	}
}

func TestClipExactLengthUnchanged(t *testing.T) {
	s := strings.Repeat("x", 500)
	if got := clip(s, 500); got != s {
		t.Fatalf("clip of an exactly 500-rune string changed it")
	}
}

func TestCLIRunnerCanceledContext(t *testing.T) {
	fakeShellRunnerForTest(t)
	needShell(t)
	r := NewRunner("sh")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := r.Run(ctx, "-c", "sleep 5")
	if err == nil || !strings.Contains(err.Error(), "context canceled") {
		t.Fatalf("err = %v, want a context canceled error", err)
	}
}

// Cancelling a call must end it even when the herdr process left a child that
// holds the output pipe open: a run that was told to stop must not keep waiting.
func TestCLIRunnerCancelDoesNotWaitForAChildHoldingThePipe(t *testing.T) {
	fakeShellRunnerForTest(t)
	needShell(t)
	r := NewRunner("sh")
	r.waitDelay = 100 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := r.Run(ctx, "-c", "sleep 30; echo unreachable")
	if err == nil {
		t.Fatal("Run returned no error after the context ended")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("Run took %v after cancel, want it bounded by the wait delay", elapsed)
	}
}
