package proc

import "time"

// fixParents returns procs with PPID 1 for every process whose parent is not
// in the list, and for every process whose parent was created after it. Windows
// never clears the parent pid of an orphan and reuses pids, so without this
// rule a stale parent would point at an unrelated process. When either
// creation time is unknown, the parent stays as the list holds it. A zero time
// in created means unknown.
func fixParents(procs []Proc, created map[int]time.Time) []Proc {
	byPID := make(map[int]struct{}, len(procs))
	for _, p := range procs {
		byPID[p.PID] = struct{}{}
	}
	out := make([]Proc, len(procs))
	copy(out, procs)
	for i := range out {
		ppid := out[i].PPID
		if _, ok := byPID[ppid]; !ok {
			out[i].PPID = 1
			continue
		}
		childTime, childKnown := created[out[i].PID]
		parentTime, parentKnown := created[ppid]
		if childKnown && parentKnown && !childTime.IsZero() && !parentTime.IsZero() && parentTime.After(childTime) {
			out[i].PPID = 1
		}
	}
	return out
}
