package term

import (
	"os"
	"runtime/debug"
	"syscall"
)

// MuteStderr points the descriptor of f, the process's stderr, at the null
// device while a live view draws, and returns the function that points it back.
// On macOS a child process starts as a copy of its parent, and the system
// library can print a line from that copy before it becomes the new program; on
// a terminal the line would land in the frame. A crash is still printed to f.
// When f is not a terminal or a step fails, nothing changes.
func MuteStderr(f *os.File) func() {
	if !IsTerminal(f) {
		return func() {}
	}
	return mute(f)
}

// mute is MuteStderr for any file, so a test can use a pipe.
func mute(f *os.File) func() {
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return func() {}
	}
	defer null.Close()
	fd := int(f.Fd())
	syscall.ForkLock.RLock()
	saved, err := syscall.Dup(fd)
	if err == nil {
		syscall.CloseOnExec(saved)
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return func() {}
	}
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
	_ = syscall.Dup2(int(null.Fd()), fd)
	return func() {
		_ = syscall.Dup2(saved, fd)
		_ = syscall.Close(saved)
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
	}
}
