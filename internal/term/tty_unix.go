//go:build unix

package term

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

// winsize asks the kernel for the terminal size of fd (TIOCGWINSZ).
func winsize(fd uintptr) (int, int, bool) {
	var ws struct{ Row, Col, Xpixel, Ypixel uint16 }
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&ws)))
	if errno != 0 {
		return 0, 0, false
	}
	return int(ws.Col), int(ws.Row), true
}

// ResizeSignals are the signals that mean the terminal size changed.
func ResizeSignals() []os.Signal {
	return []os.Signal{syscall.SIGWINCH}
}

// RawMode turns off line buffering and echo on the terminal, so one key press
// reaches the reader, and returns the function that restores the terminal. When
// stdin is not a terminal it changes nothing.
func RawMode(in *os.File) func() {
	get := exec.Command("stty", "-g")
	get.Stdin = in
	saved, err := get.Output()
	if err != nil {
		return func() {}
	}
	set := exec.Command("stty", "-icanon", "-echo", "min", "1")
	set.Stdin = in
	if err := set.Run(); err != nil {
		return func() {}
	}
	return func() {
		restore := exec.Command("stty", strings.TrimSpace(string(saved)))
		restore.Stdin = in
		_ = restore.Run()
	}
}
