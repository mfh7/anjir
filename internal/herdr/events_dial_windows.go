//go:build windows

package herdr

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
	"time"
)

const (
	// errorPipeBusy is ERROR_PIPE_BUSY: every instance of the pipe is taken.
	errorPipeBusy = syscall.Errno(231)
	// pipeBusyPause is the wait between attempts on a busy pipe.
	pipeBusyPause = 25 * time.Millisecond
	// pipeBusyLimit bounds how long a busy pipe is retried.
	pipeBusyLimit = 2 * time.Second
)

// defaultSocketPath is herdr's socket path on Windows, built from the
// environment.
func defaultSocketPath() string {
	return windowsSocketPath(os.LookupEnv)
}

// dialSocket opens the named pipe for addr. A busy pipe is retried until ctx
// ends or pipeBusyLimit passes; any other open error returns at once.
func dialSocket(ctx context.Context, addr string) (net.Conn, error) {
	name := pipeName(addr)
	deadline := time.Now().Add(pipeBusyLimit)
	for {
		f, err := os.OpenFile(name, os.O_RDWR|syscall.FILE_FLAG_OVERLAPPED, 0)
		if err == nil {
			return &pipeConn{File: f}, nil
		}
		if !errors.Is(err, errorPipeBusy) {
			return nil, fmt.Errorf("dial herdr pipe at %s: %w", addr, err)
		}
		if !time.Now().Before(deadline) {
			return nil, fmt.Errorf("dial herdr pipe at %s: %w", addr, err)
		}
		if !waitContext(ctx, pipeBusyPause) {
			return nil, fmt.Errorf("dial herdr pipe at %s: %w", addr, ctx.Err())
		}
	}
}

// waitContext waits for d, or returns false when ctx ends first.
func waitContext(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// pipeConn is a net.Conn over an overlapped named pipe file. The overlapped
// flag lets Close end a blocked Read through the runtime poller.
type pipeConn struct {
	*os.File
}

func (c *pipeConn) LocalAddr() net.Addr  { return pipeAddr(c.Name()) }
func (c *pipeConn) RemoteAddr() net.Addr { return pipeAddr(c.Name()) }

type pipeAddr string

func (a pipeAddr) Network() string { return "pipe" }
func (a pipeAddr) String() string  { return string(a) }
