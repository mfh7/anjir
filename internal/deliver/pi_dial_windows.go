//go:build windows

package deliver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"

	"github.com/mfh7/anjir/v2/internal/winpipe"
)

// dialPiSocket re-checks the Windows address file at path and opens the pipe
// it names with winpipe.DialOwn, which checks the pipe's owner before anything
// is written. A busy pipe is retried inside ctx's budget; any other open error
// returns at once. A pipe of another user, or one whose owner cannot be read,
// is a plain refusal and takes no cure.
func dialPiSocket(ctx context.Context, path string) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name, err := readPiPipeAddress(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%w: %w", errPiPipeMissing, err)
		}
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := winpipe.DialOwn(ctx, name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%w: %w", errPiPipeMissing, err)
		}
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}
