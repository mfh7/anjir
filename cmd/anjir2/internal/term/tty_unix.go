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
	restore, _ := stty(in, "-icanon", "-echo", "min", "1")
	return restore
}

// RawInput is RawMode for a line the user edits (EditLine): Ctrl-C also
// arrives as a byte instead of a signal. ok is false, and nothing changed,
// when stdin is not a terminal or stty fails.
func RawInput(in *os.File) (restore func(), ok bool) {
	return stty(in, "-icanon", "-echo", "-isig", "min", "1")
}

// stty saves the terminal settings of in, applies args, and returns the
// function that restores the saved settings.
func stty(in *os.File, args ...string) (func(), bool) {
	get := exec.Command("stty", "-g")
	get.Stdin = in
	saved, err := get.Output()
	if err != nil {
		return func() {}, false
	}
	set := exec.Command("stty", args...)
	set.Stdin = in
	if err := set.Run(); err != nil {
		return func() {}, false
	}
	return func() {
		restore := exec.Command("stty", strings.TrimSpace(string(saved)))
		restore.Stdin = in
		_ = restore.Run()
	}, true
}
