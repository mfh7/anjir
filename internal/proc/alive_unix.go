//go:build unix

package proc

import (
	"errors"
	"os"
	"syscall"
)

// Alive reports whether pid names a live process: signal 0 delivers nothing
// and only asks whether the process exists. EPERM means the process exists and
// belongs to another user, so it counts as alive. A pid that cannot be probed
// for any other reason is not alive: the caller fails closed.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = p.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}
