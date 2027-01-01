//go:build !windows

package deliver

import (
	"context"
	"net"
)

// dialPiSocket dials the unix socket at path inside ctx's budget, as the Pi
// sender always did on systems without named pipes.
func dialPiSocket(ctx context.Context, path string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", path)
}
