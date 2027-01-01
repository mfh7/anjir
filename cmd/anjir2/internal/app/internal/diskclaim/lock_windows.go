//go:build windows

package diskclaim

import (
	"os"
	"syscall"
	"unsafe"
)

// errorLockViolation is ERROR_LOCK_VIOLATION, which syscall does not name.
const errorLockViolation = syscall.Errno(33)

// LockFileEx flags used by tryLock.
const (
	lockfileExclusiveLock   = 0x00000002
	lockfileFailImmediately = 0x00000001
)

// tryLock asks for the exclusive lock on f without waiting. The locked bytes
// sit at offset 2^62 (OffsetHigh = 1<<30), far past the record, so another
// handle can still read the file. ERROR_LOCK_VIOLATION means another holder:
// Once reads that as ErrBusy. Every other failure is returned. Closing f
// releases the lock.
func tryLock(f *os.File) (bool, error) {
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")
	ol := syscall.Overlapped{Offset: 0, OffsetHigh: 1 << 30}
	r1, _, e1 := proc.Call(
		f.Fd(),
		uintptr(lockfileExclusiveLock|lockfileFailImmediately),
		0,
		1,
		0,
		uintptr(unsafe.Pointer(&ol)),
	)
	if r1 != 0 {
		return true, nil
	}
	if errno, ok := e1.(syscall.Errno); ok && errno == errorLockViolation {
		return false, nil
	}
	return false, e1
}
