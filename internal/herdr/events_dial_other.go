//go:build !windows

package herdr

import (
	"context"
	"net"
	"os"
	"path/filepath"
)

// defaultSocketPath is herdr's socket path on macOS and Linux.
func defaultSocketPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".config", "herdr", "herdr.sock")
	}
	return filepath.Join(home, ".config", "herdr", "herdr.sock")
}

// dialSocket dials the herdr unix socket.
func dialSocket(ctx context.Context, addr string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", addr)
}
