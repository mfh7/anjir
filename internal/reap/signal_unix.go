//go:build unix

package reap

import (
	"errors"
	"syscall"
)

// signal sends s to pid and, when pid leads its own process group (a child
// started in its own session or group), to that group too, unless it is the
// group of this process. A process that is already gone is no error.
func signal(pid int, s Sig) error {
	sig := syscall.SIGTERM
	if s == Kill {
		sig = syscall.SIGKILL
	}
	if pgid, err := syscall.Getpgid(pid); err == nil && pgid == pid && pgid != syscall.Getpgrp() {
		_ = syscall.Kill(-pid, sig)
	}
	if err := syscall.Kill(pid, sig); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}
