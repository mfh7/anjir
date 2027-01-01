//go:build windows

package herdr

import (
	"context"
	"fmt"
	"net"
	"os"

	"github.com/mfh7/anjir/v2/internal/winpipe"
)

// defaultSocketPath is herdr's socket path on Windows, built from the
// environment.
func defaultSocketPath() string {
	return windowsSocketPath(os.LookupEnv)
}

// dialSocket opens the named pipe for addr. A busy pipe is retried until ctx
// ends or 2 s pass; any other open error returns at once.
func dialSocket(ctx context.Context, addr string) (net.Conn, error) {
	conn, err := winpipe.Dial(ctx, pipeName(addr))
	if err != nil {
		return nil, fmt.Errorf("dial herdr pipe at %s: %w", addr, err)
	}
	return conn, nil
}
