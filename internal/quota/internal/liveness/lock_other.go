//go:build !unix

package liveness

import "os"

// tryLock reports the file as locked at once: the Go standard library has no
// flock on this system, and a lock through the platform API would be code no
// test here can run. The write stays atomic (temp file and rename), so the file
// is never torn; the cost is that two concurrent anjir2 processes can lose one
// entry, which costs one extra profile GET within the 6 hours.
func tryLock(*os.File) (bool, error) { return true, nil }
