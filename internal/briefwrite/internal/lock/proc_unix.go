//go:build unix

package lock

import (
	"errors"
	"os"
	"syscall"
)

// probesPids says whether processAlive can tell a dead pid from a live one on
// this platform. The tests of the dead-pid refusal gate on it.
const probesPids = true

// processAlive reports whether pid is a live process: signal 0 delivers
// nothing and only asks whether the process exists. EPERM means the process
// exists and belongs to another user, so it counts as alive. A pid that cannot
// be probed for any other reason is not alive: the caller fails closed.
func processAlive(pid int) bool {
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
