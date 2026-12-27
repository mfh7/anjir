//go:build unix

package disk

import "syscall"

// FreeBytes returns the bytes available to unprivileged users on the filesystem
// that holds path (syscall.Statfs: available blocks times the block size).
func FreeBytes(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil
}

// Device returns the device id of the filesystem that holds path (syscall.Stat:
// st.Dev). A stat error is returned as it is.
func Device(path string) (uint64, error) {
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		return 0, err
	}
	return uint64(st.Dev), nil
}
