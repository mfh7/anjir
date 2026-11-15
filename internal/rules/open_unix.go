//go:build unix

package rules

import (
	"os"
	"syscall"
)

// openRulesFile opens path for reading without blocking. O_NONBLOCK makes the
// open of a FIFO return at once, so the caller can refuse it by its mode
// instead of waiting for a writer.
func openRulesFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
