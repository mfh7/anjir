//go:build !unix

package briefwrite

import "os"

// openInputFile opens path for reading. A system without O_NONBLOCK has no
// FIFO to block on, so a plain open is enough.
func openInputFile(path string) (*os.File, error) {
	return os.Open(path)
}
