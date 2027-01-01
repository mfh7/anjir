//go:build !windows

package gitx

import (
	"context"
	"os/exec"
)

// shellCommand is sh -c, as it has always been.
func shellCommand(ctx context.Context, command string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", command)
}

// checkShell has nothing to check: macOS and Linux have sh.
func checkShell() error { return nil }
