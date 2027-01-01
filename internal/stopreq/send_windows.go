//go:build windows

package stopreq

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

const (
	eventModifyState = 0x0002
	manualResetEvent = 1
)

var (
	modKernel32             = syscall.NewLazyDLL("kernel32.dll")
	procCreateEventW        = modKernel32.NewProc("CreateEventW")
	procOpenEventW          = modKernel32.NewProc("OpenEventW")
	procSetEvent            = modKernel32.NewProc("SetEvent")
	procWaitForSingleObject = modKernel32.NewProc("WaitForSingleObject")
	procCloseHandle         = modKernel32.NewProc("CloseHandle")
	procSetLastError        = modKernel32.NewProc("SetLastError")
)

// listener owns this process's stop request event and the goroutine that
// watches it.
type listener struct {
	handle    syscall.Handle
	requested chan struct{}
	done      chan struct{}
	closing   atomic.Bool
	closeOnce sync.Once
}

// eventName is the per-logon-session event name of pid.
func eventName(pid int) string {
	return fmt.Sprintf("Local\\anjir2-stop-%d", pid)
}

// callFailed returns the error of a kernel32 call. LazyProc.Call returns
// Errno(0) as a non-nil error after a successful call.
func callFailed(err error, fallback string) error {
	if errno, ok := err.(syscall.Errno); ok {
		if errno == 0 {
			return errors.New(fallback)
		}
		return errno
	}
	if err == nil {
		return errors.New(fallback)
	}
	return err
}

func undelivered(pid int, err error) error {
	return fmt.Errorf("stop request could not be delivered to pid %d: no stop event, because the process is another program, has ended, is an older anjir2, has not created it yet, or is in another logon session: %w", pid, err)
}

// Send opens the stop request event of pid and sets it. sig is unused because
// Windows has no signal for another process.
func Send(pid int, sig os.Signal) error {
	_ = sig
	name, err := syscall.UTF16PtrFromString(eventName(pid))
	if err != nil {
		return undelivered(pid, err)
	}
	h, _, e1 := procOpenEventW.Call(eventModifyState, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return undelivered(pid, callFailed(e1, "OpenEventW failed"))
	}
	ok, _, e2 := procSetEvent.Call(h)
	if ok == 0 {
		err := callFailed(e2, "SetEvent failed")
		procCloseHandle.Call(h)
		return fmt.Errorf("stop request could not be delivered to pid %d: setting the stop event failed: %w", pid, err)
	}
	procCloseHandle.Call(h)
	return nil
}

// Listen creates this process's stop request event and returns a channel
// closed when another process sets it. An event already under the name is an
// error: another process owns it, and its handle is closed and not taken over.
func Listen() (<-chan struct{}, func(), error) {
	pid := os.Getpid()
	name, err := syscall.UTF16PtrFromString(eventName(pid))
	if err != nil {
		return nil, nil, fmt.Errorf("stop request event: %w", err)
	}

	runtime.LockOSThread()
	_, _, _ = procSetLastError.Call(0)
	r1, _, e1 := procCreateEventW.Call(0, manualResetEvent, 0, uintptr(unsafe.Pointer(name)))
	runtime.UnlockOSThread()

	if r1 == 0 {
		return nil, nil, fmt.Errorf("stop request event %s: %w", eventName(pid), callFailed(e1, "CreateEventW failed"))
	}
	h := syscall.Handle(r1)
	if errno, ok := e1.(syscall.Errno); ok && errno == syscall.ERROR_ALREADY_EXISTS {
		procCloseHandle.Call(uintptr(h))
		return nil, nil, fmt.Errorf("stop request event %s already exists: %w", eventName(pid), errno)
	}
	l := &listener{
		handle:    h,
		requested: make(chan struct{}),
		done:      make(chan struct{}),
	}
	go l.wait()
	return l.requested, l.close, nil
}

// wait closes requested when the event is set by a stop request. A wake from
// close is not a stop request, so it leaves requested open.
func (l *listener) wait() {
	defer close(l.done)
	r1, _, _ := procWaitForSingleObject.Call(uintptr(l.handle), uintptr(syscall.INFINITE))
	if r1 == uintptr(syscall.WAIT_OBJECT_0) && !l.closing.Load() {
		close(l.requested)
	}
}

// close marks the listener closing, wakes the waiter, waits for it to end and
// closes the handle. A second call does nothing.
func (l *listener) close() {
	l.closeOnce.Do(func() {
		l.closing.Store(true)
		procSetEvent.Call(uintptr(l.handle))
		<-l.done
		procCloseHandle.Call(uintptr(l.handle))
	})
}
