//go:build !unix && !windows

package app

import (
	"os"
	"syscall"
)

// gateProcAttr has no process group to set on this platform; the snapshot and
// the pid kill are what remains.
func gateProcAttr() *syscall.SysProcAttr { return nil }

// realGateSignals has no group and no stop signal on this platform: only the
// pid kill remains.
var realGateSignals = gateSignals{
	stopGroup: func(int) {},
	killGroup: func(int) {},
	stop:      func(int) {},
	kill: func(pid int) {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Kill()
		}
	},
}

// joinGateTree has no job on this platform: kill stops the tree through
// killGateTree and release does nothing.
func joinGateTree(p *os.Process) (kill, release func()) {
	pid := p.Pid
	return func() { killGateTree(pid) }, func() {}
}
