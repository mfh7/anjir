//go:build !unix

package lock

// probesPids says whether processAlive can tell a dead pid from a live one on
// this platform. The tests of the dead-pid refusal gate on it.
const probesPids = false

// processAlive cannot tell whether a process exists on this platform, so it
// reports every positive pid alive: a lock is refused rather than taken over
// beside a call that may still be running.
func processAlive(pid int) bool {
	return pid > 0
}
