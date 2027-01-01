package reap

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/proc"
)

// TestPlanPicksOrphansOfUserSystemd: a user's systemd takes orphans as pid 1
// does, by command line and by folder. A child of any other process, also of one
// that only looks like that systemd, is no orphan, and the systemd is never picked.
func TestPlanPicksOrphansOfUserSystemd(t *testing.T) {
	wt := absPath("/wt/t-1")
	for _, tt := range []struct {
		name          string
		parentPPID    int
		parentCommand string
		want          []int
	}{
		{"user systemd", 1, "/usr/lib/systemd/systemd --user", []int{60, 61, 70, 71}},
		{"user systemd with more arguments", 1, "/lib/systemd/systemd --log-level=info --user", []int{60, 61, 70, 71}},
		{"systemd without --user", 1, "/usr/lib/systemd/systemd-journald", nil},
		{"system systemd in a container", 1, "/usr/lib/systemd/systemd --system", nil},
		{"systemd not below pid 1", 40, "/usr/lib/systemd/systemd --user", nil},
		{"--user of another program", 1, "/usr/bin/dbus-daemon --user", nil},
		{"a shell", 1, "-zsh", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			all := []proc.Proc{
				procAt(1, 0, "/sbin/init", "/"),
				procAt(40, 1, "sshd", "/"),
				procAt(50, tt.parentPPID, tt.parentCommand, "/"),
				procAt(60, 50, "node "+wt+"/server.js", "/"),
				procAt(61, 60, "node worker.js", "/"),
				procAt(70, 50, "npm run dev", wt),
				procAt(71, 70, "node "+wt+"/node_modules/.bin/vite", wt),
				procAt(80, 50, "node other.js", "/elsewhere"),
			}
			if got := pidsOf(Plan(all, nil, []string{wt}, 999)); !slices.Equal(got, tt.want) {
				t.Errorf("Plan = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestReaperReadsFoldersOfUserSystemdOrphans: the reaper asks for the working
// folder of the systemd's children too, so it picks a tree by its folder and
// names an orphan that only stands there.
func TestReaperReadsFoldersOfUserSystemdOrphans(t *testing.T) {
	wt := absPath("/wt/t-1")
	cwds := map[int]string{70: wt, 90: wt}
	var asked []int
	rp := &Reaper{Self: 999, Ops: Ops{
		List: func(context.Context) ([]proc.Proc, error) {
			return []proc.Proc{
				procAt(1, 0, "/sbin/init", ""),
				procAt(50, 1, "/usr/lib/systemd/systemd --user", ""),
				procAt(70, 50, "npm run dev", ""),
				procAt(71, 70, "node "+wt+"/node_modules/.bin/vite", ""),
				procAt(90, 50, "sleep 98765", ""),
			}, nil
		},
		Cwd: func(_ context.Context, pids []int) (map[int]string, error) {
			asked = pids
			return cwds, nil
		},
	}}
	got, err := rp.Plan(context.Background(), "", []string{wt})
	if want := []int{70, 71}; !slices.Equal(pidsOf(got), want) {
		t.Errorf("Plan = %v, want %v", pidsOf(got), want)
	}
	if want := []int{50, 70, 90}; !slices.Equal(asked, want) {
		t.Errorf("Cwd pids = %v, want %v", asked, want)
	}
	if !OnlyLeftAlone(err) || !strings.Contains(err.Error(), `pid 90 left alone: "sleep 98765" in `+wt) {
		t.Errorf("Plan error = %v, want only pid 90 left alone", err)
	}
}
