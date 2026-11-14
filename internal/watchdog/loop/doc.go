// Package loop is the long-running watchdog loop. It observes the runs and the
// manager, hands what it sees to the rules of package watchdog, and carries out
// the actions the rules return: the observer, the executor, the single-instance
// lock, the heartbeat and the checkpoints of one watchdog process.
package loop
