//go:build unix

package briefwrite

import (
	"os"
	"syscall"
)

// openInputFile opens path for reading without blocking. O_NONBLOCK makes the
// open of a FIFO return at once, so Read can refuse it by its mode instead of
// waiting for a writer.
func openInputFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
