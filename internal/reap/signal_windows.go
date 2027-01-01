//go:build windows

package reap

import (
	"syscall"

	"github.com/mfh7/anjir/v2/internal/proc"
)

// signal ends pid at once: Windows has no polite stop for another console's
// process, so Term and Kill both call TerminateProcess and only the pid ends.
// A pid that is not positive or does not fit in 32 bits opens nothing. After
// an error proc.Alive decides: one just ended can answer access denied.
func signal(pid int, s Sig) error {
	if pid <= 0 || uint64(pid) > uint64(^uint32(0)) {
		return nil
	}
	h, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		if proc.Alive(pid) {
			return err
		}
		return nil
	}
	defer syscall.CloseHandle(h)
	if err := syscall.TerminateProcess(h, 1); err != nil && proc.Alive(pid) {
		return err
	}
	return nil
}
