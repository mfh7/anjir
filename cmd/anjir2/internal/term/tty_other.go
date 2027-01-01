//go:build !unix && !windows

package term

import "os"

// This file covers the systems that are neither unix nor Windows, such as
// plan9 and js/wasm.

// winsize has no answer; the caller falls back to COLUMNS and LINES.
func winsize(fd uintptr) (int, int, bool) {
	return 0, 0, false
}

// ResizeSignals has no resize signal on these systems.
func ResizeSignals() []os.Signal {
	return nil
}

// RawMode leaves the terminal as it is on these systems.
func RawMode(in *os.File) func() {
	return func() {}
}

// RawInput has no raw mode on these systems: ok is false, so no line is edited.
func RawInput(in *os.File) (restore func(), ok bool) {
	return func() {}, false
}
