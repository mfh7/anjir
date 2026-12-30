package board

import (
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/seatbg"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestBuildTeamBackgroundWhat: a waiting (bg) seat carries the stored job; a seat
// in any other state carries none, even when the setting still holds a text.
func TestBuildTeamBackgroundWhat(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	settings := map[string]string{
		"manager.pane":                   "m1",
		"seat.manager.background":        bgAt(-10 * time.Second),
		"seat.manager.background-what":   "make all (+1 more)",
		"architect.pane":                 "a1",
		"seat.architect.background":      bgAt(-10 * time.Second),
		"seat.architect.background-what": "sleep 9",
	}
	probe := map[string]PaneStatus{
		"m1": {Exists: true, HasAgent: true, Status: "idle"},
		"a1": {Exists: true, HasAgent: true, Status: "working"},
	}
	team := buildTeam(settings, nil, probe, nil, testRoles, testNow)
	if team[0].State != "waiting (bg)" || team[0].Background != "make all (+1 more)" {
		t.Errorf("manager = %q / %q", team[0].State, team[0].Background)
	}
	if team[1].State != "working" || team[1].Background != "" {
		t.Errorf("architect = %q / %q, want working and no job", team[1].State, team[1].Background)
	}
}

// TestSeatStateIsTheSharedRule: the board and the watchdog's all-idle rule give
// the same answer, because seatState calls seatbg.Waiting.
func TestSeatStateIsTheSharedRule(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for _, state := range []string{"idle", "done", "working", "blocked", "gone"} {
		for _, d := range []time.Duration{-time.Hour, -61 * time.Second, -60 * time.Second, 0, 60 * time.Second, 61 * time.Second} {
			bg := bgAt(d)
			want := seatbg.Waiting(state, bg, testNow)
			got := seatState(state, bg, testNow) == waitingBG
			if got != want {
				t.Errorf("state %s age %v: board %v, seatbg %v", state, d, got, want)
			}
		}
	}
}
