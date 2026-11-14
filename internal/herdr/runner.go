package herdr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// CLIRunner runs a herdr binary and returns its standard output. On a
// non-zero exit the error carries the binary's stderr.
type CLIRunner struct {
	bin string
	// waitDelay is how long Run waits for the output pipes after the context
	// was cancelled or the process exited. A field so a test shortens it on
	// its own runner, never a package variable a goroutine could race.
	waitDelay time.Duration
}

// NewRunner returns a Runner that execs the given binary. An empty bin means
// "herdr" found on the PATH.
func NewRunner(bin string) *CLIRunner {
	if bin == "" {
		bin = "herdr"
	}
	return &CLIRunner{bin: bin, waitDelay: 2 * time.Second}
}

// Run execs bin with args and returns stdout. If the binary exits non-zero,
// the returned error contains its stderr (or the exec error when there is
// none). Argument values are clipped in error text, since a prompt can be
// large.
func (r *CLIRunner) Run(ctx context.Context, args ...string) (string, error) {
	if err := guardRealHerdr(); err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, r.bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// Cancelling the context kills the herdr process, but a child it left running
	// would keep the output pipe open and make Wait block until that child exits.
	cmd.WaitDelay = r.waitDelay
	err := cmd.Run()
	if err == nil {
		return stdout.String(), nil
	}
	if msg := strings.TrimSpace(stderr.String()); msg != "" {
		return stdout.String(), fmt.Errorf("herdr: %s", clip(msg, 500))
	}
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return stdout.String(), fmt.Errorf("herdr %s: %w", clip(strings.Join(args, " "), 200), ctx.Err())
	}
	return stdout.String(), fmt.Errorf("herdr %s: %w", clip(strings.Join(args, " "), 200), err)
}

// clip shortens s to at most n runes, appending an ellipsis when it cut.
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
