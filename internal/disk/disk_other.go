//go:build !unix

package disk

// FreeBytes reports ErrUnknown: this platform has no statfs call here, so the
// guard never blocks on it.
func FreeBytes(string) (uint64, error) { return 0, ErrUnknown }

// Device reports ErrUnknown: this platform has no device id here.
func Device(string) (uint64, error) { return 0, ErrUnknown }
