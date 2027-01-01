package proc

import (
	"reflect"
	"testing"
	"time"
)

// TestParentPID checks the Windows parent rule: a parent that is present and
// older stays, a missing or younger parent becomes pid 1, and an unknown
// creation time leaves the parent as the list gave it.
func TestParentPID(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	later := base.Add(time.Hour)
	tests := []struct {
		name    string
		procs   []Proc
		created map[int]time.Time
		want    int
	}{
		{
			name:    "parent present and older",
			procs:   []Proc{{PID: 10, PPID: 20}, {PID: 20, PPID: 1}},
			created: map[int]time.Time{10: later, 20: base},
			want:    20,
		},
		{
			name:    "parent missing",
			procs:   []Proc{{PID: 10, PPID: 20}},
			created: map[int]time.Time{10: base},
			want:    1,
		},
		{
			name:    "parent younger",
			procs:   []Proc{{PID: 10, PPID: 20}, {PID: 20, PPID: 1}},
			created: map[int]time.Time{10: base, 20: later},
			want:    1,
		},
		{
			name:    "same creation time",
			procs:   []Proc{{PID: 10, PPID: 20}, {PID: 20, PPID: 1}},
			created: map[int]time.Time{10: base, 20: base},
			want:    20,
		},
		{
			name:    "unknown child time",
			procs:   []Proc{{PID: 10, PPID: 20}, {PID: 20, PPID: 1}},
			created: map[int]time.Time{20: base},
			want:    20,
		},
		{
			name:    "unknown parent time",
			procs:   []Proc{{PID: 10, PPID: 20}, {PID: 20, PPID: 1}},
			created: map[int]time.Time{10: base},
			want:    20,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := fixParents(tc.procs, tc.created)
			if got[0].PPID != tc.want {
				t.Fatalf("fixParents PPID = %d, want %d", got[0].PPID, tc.want)
			}
			if !reflect.DeepEqual(got[1:], tc.procs[1:]) {
				t.Fatalf("fixParents changed other processes: %+v, want %+v", got[1:], tc.procs[1:])
			}
		})
	}
}
