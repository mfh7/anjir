//go:build !unix

package rules

import "os"

// openRulesFile opens path for reading. A system without O_NONBLOCK has no
// FIFO to block on, so a plain open is enough.
func openRulesFile(path string) (*os.File, error) {
	return os.Open(path)
}
