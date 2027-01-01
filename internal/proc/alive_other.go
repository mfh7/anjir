//go:build !unix && !windows

package proc

// Alive reports whether pid names a live process. This platform cannot ask the
// kernel, so every positive pid counts as alive: a caller refuses to take over
// beside a process that may still be running.
func Alive(pid int) bool { return pid > 0 }
