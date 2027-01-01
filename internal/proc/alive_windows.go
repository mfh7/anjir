//go:build windows

package proc

import (
	"errors"
	"syscall"
)

// Alive reports whether pid names a live process. A pid that is not positive
// or does not fit in 32 bits names nothing. OpenProcess asks for SYNCHRONIZE
// only: ERROR_ACCESS_DENIED means the process exists and belongs to another
// user, so it counts as alive, and any other open error is dead. An ended
// process can still be opened while somebody holds a handle to it, so the
// handle is asked whether it has ended: only WAIT_TIMEOUT counts as alive.
func Alive(pid int) bool {
	if pid <= 0 || uint64(pid) > uint64(^uint32(0)) {
		return false
	}
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return errors.Is(err, syscall.ERROR_ACCESS_DENIED)
	}
	defer syscall.CloseHandle(h)
	event, err := syscall.WaitForSingleObject(h, 0)
	return err == nil && event == syscall.WAIT_TIMEOUT
}
