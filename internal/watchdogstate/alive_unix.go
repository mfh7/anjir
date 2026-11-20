//go:build unix

package watchdogstate

import (
	"errors"
	"syscall"
)

// processAlive reports whether pid names a live process. Signal 0 asks the
// kernel without sending anything. EPERM means the process exists but belongs
// to another user, so it counts as alive.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	if err == nil {
		return true
	}
	return errors.Is(err, syscall.EPERM)
}
