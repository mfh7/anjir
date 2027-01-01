//go:build windows

package app

import (
	"os"
	"syscall"
)

var (
	modKernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW         = modKernel32.NewProc("CreateJobObjectW")
	procAssignProcessToJobObject = modKernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject       = modKernel32.NewProc("TerminateJobObject")
)

// gateProcAttr has no process group to set on Windows. The job object that
// joinGateTree makes holds the tree.
func gateProcAttr() *syscall.SysProcAttr { return nil }

// realGateSignals has no group and no stop signal on Windows: only the pid
// kill remains.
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

// joinGateTree puts the gate command in a fresh job object, so that kill ends
// the command together with every descendant that joined it, also when the
// parent between them has ended. A child that the command starts between its
// start and this join stays outside the job: os/exec gives no suspended start
// to close that gap. When the job cannot be created or joined, kill falls back
// to killGateTree on the first process.
func joinGateTree(p *os.Process) (kill, release func()) {
	pid := p.Pid
	fallback := func() { killGateTree(pid) }
	r1, _, _ := procCreateJobObjectW.Call(0, 0)
	if r1 == 0 {
		return fallback, func() {}
	}
	job := syscall.Handle(r1)
	joined := false
	err := p.WithHandle(func(h uintptr) {
		ok, _, _ := procAssignProcessToJobObject.Call(uintptr(job), h)
		joined = ok != 0
	})
	if err != nil || !joined {
		_ = syscall.CloseHandle(job)
		return fallback, func() {}
	}
	kill = func() {
		ok, _, _ := procTerminateJobObject.Call(uintptr(job), 1)
		if ok == 0 {
			killGateTree(pid)
		}
	}
	release = func() { _ = syscall.CloseHandle(job) }
	return kill, release
}
