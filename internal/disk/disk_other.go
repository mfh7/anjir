//go:build !unix && !windows

package disk

// FreeBytes reports ErrUnknown: a system that is neither unix nor Windows has
// no statfs call here, so the guard never blocks on it.
func FreeBytes(string) (uint64, error) { return 0, ErrUnknown }

// Device reports ErrUnknown: a system that is neither unix nor Windows has no
// device id here.
func Device(string) (uint64, error) { return 0, ErrUnknown }
