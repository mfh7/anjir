//go:build unix

package app

import (
	"os"
	"syscall"
)

// gateProcAttr puts the gate command in its own process group, so the group
// kill reaches every child that stayed in it.
func gateProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

// realGateSignals sends the signals of killGateTree. Every error is ignored: a
// process or group that is already gone needs no signal.
var realGateSignals = gateSignals{
	stopGroup: func(pid int) { _ = syscall.Kill(-pid, syscall.SIGSTOP) },
	killGroup: func(pid int) { _ = syscall.Kill(-pid, syscall.SIGKILL) },
	stop:      func(pid int) { _ = syscall.Kill(pid, syscall.SIGSTOP) },
	kill:      func(pid int) { _ = syscall.Kill(pid, syscall.SIGKILL) },
}

// joinGateTree has no job to join here: kill stops the tree through
// killGateTree and release does nothing.
func joinGateTree(p *os.Process) (kill, release func()) {
	pid := p.Pid
	return func() { killGateTree(pid) }, func() {}
}
