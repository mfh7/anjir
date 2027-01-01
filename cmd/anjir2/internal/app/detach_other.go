//go:build !unix && !windows

package app

import "syscall"

// detachedAttr has no session to leave on this platform; the child is started
// without a terminal either way, because its stdin, stdout and stderr are not
// the run's.
func detachedAttr() *syscall.SysProcAttr { return nil }
