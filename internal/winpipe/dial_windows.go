//go:build windows

package winpipe

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
	"time"
	"unsafe"
)

const (
	// errorPipeBusy is ERROR_PIPE_BUSY: every instance of the pipe is taken.
	errorPipeBusy = syscall.Errno(231)
	// pipeBusyPause is the wait between attempts on a busy pipe.
	pipeBusyPause = 25 * time.Millisecond
	// pipeBusyLimit bounds how long a busy pipe is retried.
	pipeBusyLimit = 2 * time.Second

	// seKernelObject is SE_KERNEL_OBJECT, the object type of a named pipe.
	seKernelObject = 6
	// ownerSecurityInformation asks GetSecurityInfo for the owner only.
	ownerSecurityInformation = 0x00000001
)

var procGetSecurityInfo = syscall.NewLazyDLL("advapi32.dll").NewProc("GetSecurityInfo")

// Dial opens the named pipe at name. A busy pipe is retried every pipeBusyPause
// until ctx ends or pipeBusyLimit passes; any other open error returns at once.
// Errors come back without a prefix.
func Dial(ctx context.Context, name string) (net.Conn, error) {
	deadline := time.Now().Add(pipeBusyLimit)
	for {
		f, err := os.OpenFile(name, os.O_RDWR|syscall.FILE_FLAG_OVERLAPPED, 0)
		if err == nil {
			return &pipeConn{File: f}, nil
		}
		if !errors.Is(err, errorPipeBusy) {
			return nil, err
		}
		if !time.Now().Before(deadline) {
			return nil, err
		}
		if !waitContext(ctx, pipeBusyPause) {
			return nil, ctx.Err()
		}
	}
}

// DialOwn opens the named pipe at name like Dial, then checks that the pipe is
// owned by this user or by the token's default owner. On any error the
// connection is closed and nil is returned. Nothing is written to the pipe
// before the check passes.
func DialOwn(ctx context.Context, name string) (net.Conn, error) {
	conn, err := Dial(ctx, name)
	if err != nil {
		return nil, err
	}
	owner, err := pipeOwner(conn)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("pipe %s: owner could not be read: %w", name, err)
	}
	user, defaultOwner, err := processOwners()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("pipe %s: owner could not be read: %w", name, err)
	}
	if !ownerMatches(owner, user, defaultOwner) {
		conn.Close()
		return nil, fmt.Errorf("pipe %s belongs to another user (owner %s)", name, owner)
	}
	return conn, nil
}

// syscallConner is a connection that exposes its handle. Use SyscallConn, not
// Fd: Fd detaches the file from the poller and breaks deadlines and Close.
type syscallConner interface {
	SyscallConn() (syscall.RawConn, error)
}

// pipeOwner reads the owner SID of the pipe behind conn as a string.
func pipeOwner(conn net.Conn) (string, error) {
	sc, ok := conn.(syscallConner)
	if !ok {
		return "", errors.New("connection does not expose its handle")
	}
	raw, err := sc.SyscallConn()
	if err != nil {
		return "", err
	}
	var owner string
	var ownerErr error
	if err := raw.Control(func(fd uintptr) {
		owner, ownerErr = handleOwner(syscall.Handle(fd))
	}); err != nil {
		return "", err
	}
	if ownerErr != nil {
		return "", ownerErr
	}
	return owner, nil
}

// handleOwner reads the owner SID of the object behind h. GetSecurityInfo
// allocates the security descriptor that the owner SID points into, so the SID
// is read before LocalFree.
func handleOwner(h syscall.Handle) (string, error) {
	var owner *syscall.SID
	var sd uintptr
	r1, _, _ := procGetSecurityInfo.Call(
		uintptr(h),
		uintptr(seKernelObject),
		uintptr(ownerSecurityInformation),
		uintptr(unsafe.Pointer(&owner)),
		0, 0, 0,
		uintptr(unsafe.Pointer(&sd)),
	)
	if r1 != 0 {
		return "", syscall.Errno(r1)
	}
	if sd == 0 {
		return "", errors.New("security descriptor is nil")
	}
	defer syscall.LocalFree(syscall.Handle(sd))
	if owner == nil {
		return "", errors.New("owner SID is nil")
	}
	return owner.String()
}

// processOwners returns this process token's user SID and default owner SID as
// strings. The token is closed before returning.
func processOwners() (user, defaultOwner string, err error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return "", "", err
	}
	defer token.Close()

	tu, err := token.GetTokenUser()
	if err != nil {
		return "", "", err
	}
	if tu == nil || tu.User.Sid == nil {
		return "", "", errors.New("token user SID is nil")
	}
	user, err = tu.User.Sid.String()
	if err != nil {
		return "", "", err
	}
	defaultOwner, err = tokenOwnerString(token)
	if err != nil {
		return "", "", err
	}
	return user, defaultOwner, nil
}

// tokenOwnerString returns the default owner SID of token as a string.
func tokenOwnerString(token syscall.Token) (string, error) {
	info, err := tokenOwnerInfo(token)
	if err != nil {
		return "", err
	}
	owner := *(**syscall.SID)(info)
	if owner == nil {
		return "", errors.New("token owner SID is nil")
	}
	return owner.String()
}

// tokenOwnerInfo returns the raw TOKEN_OWNER information of token in a buffer
// returned as an unsafe.Pointer, as the standard library's Token.GetTokenUser
// does. Windows writes an absolute pointer into the buffer, so it must live on
// the heap rather than possibly on the stack.
func tokenOwnerInfo(token syscall.Token) (unsafe.Pointer, error) {
	var need uint32
	err := syscall.GetTokenInformation(token, syscall.TokenOwner, nil, 0, &need)
	if err != nil && !errors.Is(err, syscall.ERROR_INSUFFICIENT_BUFFER) {
		return nil, err
	}
	if need == 0 {
		return nil, errors.New("token owner has no data")
	}
	buf := make([]byte, need)
	if err := syscall.GetTokenInformation(token, syscall.TokenOwner, &buf[0], uint32(len(buf)), &need); err != nil {
		return nil, err
	}
	return unsafe.Pointer(&buf[0]), nil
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
