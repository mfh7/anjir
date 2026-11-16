//go:build unix

package app

import "syscall"

// detachedAttr puts the child in its own session, so it survives the run's
// terminal and signals: the watchdog outlives the run that started it.
func detachedAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}
