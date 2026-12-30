package board

import (
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestSnapshotReadsActivity: a snapshot loaded from the ledger carries the
// architect's stored activity on its team row.
func TestSnapshotReadsActivity(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo, l := queueRepo(t)
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	if err := l.SetSetting(ActivityKey("architect"), ActivityValue(now.Add(-3*time.Minute), "t1", "brief check A.md")); err != nil {
		t.Fatal(err)
	}
	s, err := LoadWith(repo, Options{Probe: seatProbe("working", "idle"), Now: now})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range s.Team {
		if m.Role == RoleArchitect {
			if m.Activity != "brief check A.md" || !m.ActivitySince.Equal(now.Add(-3*time.Minute)) {
				t.Errorf("architect activity = %q / %v, want the stored brief check", m.Activity, m.ActivitySince)
			}
			return
		}
	}
	t.Fatalf("no architect row in %+v", s.Team)
}

// TestBuildTeamActivity: the manager and architect rows carry the activity
// recorded under ActivityKey and its start, whatever herdr reports; a
// malformed value carries none.
func TestBuildTeamActivity(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	since := testNow.Add(-7 * time.Minute)
	settings := map[string]string{
		"manager.pane":         "m1",
		"manager.activity":     "not a time|x",
		"architect.pane":       "a1",
		"architect.activity":   ActivityValue(since, "t2", "brief check INSTSYM-architect-task.md"),
		"seat.architect.model": "opus-5-5",
	}
	probe := map[string]PaneStatus{
		"m1": {Exists: true, HasAgent: true, Status: "working"},
		"a1": {Exists: true, HasAgent: true, Status: "idle"},
	}
	team := buildTeam(settings, nil, probe, nil, testRoles, testNow)
	if team[0].Activity != "" || !team[0].ActivitySince.IsZero() {
		t.Errorf("manager activity = %q / %v, want none for a malformed value", team[0].Activity, team[0].ActivitySince)
	}
	if team[1].Activity != "brief check INSTSYM-architect-task.md" || !team[1].ActivitySince.Equal(since) {
		t.Errorf("architect activity = %q / %v, want the brief check since %v", team[1].Activity, team[1].ActivitySince, since)
	}
	if team[1].State != "idle" {
		t.Errorf("architect state = %q, want herdr's idle unchanged", team[1].State)
	}
}

// TestParseActivity: a value needs a whole-second time, a token and a text; the
// text keeps a "|".
func TestParseActivity(t *testing.T) {
	at := time.Unix(1795876800, 0)
	if since, text, ok := ParseActivity(ActivityValue(at, "1-2-3", "brief check a|b.md")); !ok || !since.Equal(at) || text != "brief check a|b.md" {
		t.Errorf("round trip = %v %q %v", since, text, ok)
	}
	for _, v := range []string{"", "1795876800|brief check A.md", "1795876800||brief check A.md", "1795876800|t|", "x|t|brief check A.md"} {
		if _, _, ok := ParseActivity(v); ok {
			t.Errorf("ParseActivity(%q) ok, want refused", v)
		}
	}
}
