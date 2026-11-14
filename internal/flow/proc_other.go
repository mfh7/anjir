//go:build !unix

package flow

// processAlive cannot tell whether a process exists on this platform, so it
// reports every positive pid alive: a resume is refused rather than launched
// beside a client that may still be running.
func processAlive(pid int) bool {
	return pid > 0
}
