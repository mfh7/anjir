//go:build !unix && !windows

package diskclaim

import (
	"errors"
	"os"
)

// tryLock reports that locking is unavailable: the Go standard library has no
// flock on this system, so the caller falls back rather than pretend the lock
// is held.
func tryLock(*os.File) (bool, error) {
	return false, errors.New("diskclaim: file locking is unavailable on this system")
}
