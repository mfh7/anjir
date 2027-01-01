//go:build windows

package app

import "syscall"

// createNoWindow is CREATE_NO_WINDOW: the child gets a console of its own that
// has no window. DETACHED_PROCESS is wrong here, because it gives the child no
// console at all, and then every console program the child starts (git, for
// one) opens a window.
const createNoWindow = 0x08000000

// detachedAttr gives the child a hidden console of its own and its own process
// group, so closing the console of the pane does not end it. Programs the
// child starts share that console.
func detachedAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		CreationFlags: createNoWindow | syscall.CREATE_NEW_PROCESS_GROUP,
	}
}
