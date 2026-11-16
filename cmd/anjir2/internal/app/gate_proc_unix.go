//go:build unix

package app

import "syscall"

// gateProcAttr puts the gate command in its own process group, so the group
// kill reaches every child that stayed in it.
func gateProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

// killGateGroup sends SIGKILL to the process group led by pid. The error is
// ignored: a group that is already gone needs no signal.
func killGateGroup(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}
