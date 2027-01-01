//go:build !unix && !windows

package liveness

import "os"

// tryLock reports the file as locked at once: this system is neither unix nor
// Windows, so there is no flock call here. The write stays atomic (temp file
// and rename), so the file is never torn; the cost is that two concurrent
// anjir2 processes can lose one entry, which costs one extra profile GET within
// the 6 hours.
func tryLock(*os.File) (bool, error) { return true, nil }
