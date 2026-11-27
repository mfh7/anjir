//go:build !unix

package term

import "os"

// winsize has no answer off unix; the caller falls back to COLUMNS and LINES.
func winsize(fd uintptr) (int, int, bool) {
	return 0, 0, false
}

// ResizeSignals has no resize signal off unix.
func ResizeSignals() []os.Signal {
	return nil
}

// RawMode leaves the terminal as it is off unix.
func RawMode(in *os.File) func() {
	return func() {}
}

// RawInput has no raw mode off unix: ok is false, so no line is edited.
func RawInput(in *os.File) (restore func(), ok bool) {
	return func() {}, false
}
