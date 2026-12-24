package reap

import (
	"path"
	"slices"
	"strings"

	"github.com/mfh7/anjir/v2/internal/proc"
)

// orphanParents returns the pids the kernel gives an orphan to: pid 1, and on
// Linux each user's systemd, which takes the orphans of everything started
// below it. A systemd counts only as a child of pid 1 that runs with --user.
func orphanParents(all []proc.Proc) map[int]bool {
	parents := map[int]bool{1: true}
	for _, p := range all {
		args := strings.Fields(p.Command)
		if p.PPID == 1 && len(args) > 1 && path.Base(args[0]) == "systemd" && slices.Contains(args[1:], "--user") {
			parents[p.PID] = true
		}
	}
	return parents
}
