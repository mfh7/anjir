package app

// SetFreeBytes replaces the free-space reader of the disk guard for a test of
// package app_test, and returns the function that restores the reader.
func SetFreeBytes(f func(path string) (uint64, error)) (restore func()) {
	old := freeBytes
	freeBytes = f
	return func() { freeBytes = old }
}
