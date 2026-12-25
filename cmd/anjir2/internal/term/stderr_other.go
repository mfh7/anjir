//go:build !darwin

package term

import "os"

// MuteStderr changes nothing: only macOS prints from a child process before it
// becomes the new program.
func MuteStderr(*os.File) func() { return func() {} }
