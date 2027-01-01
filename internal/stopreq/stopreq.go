// Package stopreq carries the stop request of one anjir2 process to another:
// a signal on macOS and Linux, a named event on Windows.
package stopreq

// Word names the stop request in text: "stop request" on Windows, where no
// signal reaches another process, and the signal name elsewhere.
func Word(goos, signal string) string {
	if goos == "windows" {
		return "stop request"
	}
	return signal
}
