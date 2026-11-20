//go:build !unix

package watchdogstate

// processAlive cannot ask the kernel on this platform, so a claim that has not
// lapsed counts as held: the board then says "running" and a start decision
// starts nothing, which is the safe reading.
func processAlive(pid int) bool { return pid > 0 }
