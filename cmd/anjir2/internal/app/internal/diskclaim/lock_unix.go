//go:build unix

package diskclaim

import (
	"os"
	"syscall"
)

// tryLock asks for the exclusive lock on f without blocking. A busy file and an
// interrupted call are both a plain no; Once reports ErrBusy and Seen skips the
// volume. syscall.EWOULDBLOCK equals EAGAIN, so one comparison covers both.
func tryLock(f *os.File) (bool, error) {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	switch err {
	case nil:
		return true, nil
	case syscall.EWOULDBLOCK, syscall.EINTR:
		return false, nil
	}
	return false, err
}
