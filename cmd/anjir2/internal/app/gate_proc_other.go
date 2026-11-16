//go:build !unix

package app

import "syscall"

// gateProcAttr has no process group to set on this platform; the snapshot and
// the pid kill are what remains.
func gateProcAttr() *syscall.SysProcAttr { return nil }

// killGateGroup does nothing on this platform, which has no Unix group kill.
func killGateGroup(int) {}
