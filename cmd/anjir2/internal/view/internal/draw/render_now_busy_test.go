package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// TestNowBoxBusySeats: the now box says "Seats at work." and draws one line per
// busy manager or architect instead of "All quiet." (D-1668); a manager that is
// only working, and a writer or reviewer row, draw no line.
func TestNowBoxBusySeats(t *testing.T) {
	now := providersIdleNow()
	mgr := board.Member{Seat: "manager", Role: board.RoleManager, State: "working"}
	arch := board.Member{Seat: "architect", Role: board.RoleArchitect, State: "idle"}
	writer := board.Member{Seat: "code-writer", Role: board.RoleWriter, State: "working", Task: "T-9"}
	with := func(m board.Member, f func(*board.Member)) board.Member { f(&m); return m }
	quiet := "│ ✓ All quiet. No ticket runs, none is stopped, no decision waits for you."
	busy := "│ ● Seats at work. No ticket runs, none is stopped, no decision waits for you."
	for _, tc := range []struct {
		name  string
		team  []board.Member
		first string
		lines []string
	}{
		{"nobody busy", []board.Member{arch}, quiet, nil},
		{"manager only working", []board.Member{mgr, arch, writer}, quiet, nil},
		{"architect working", []board.Member{mgr, with(arch, func(m *board.Member) { m.State = "working" })}, busy,
			[]string{"│   architect working"}},
		{"background job", []board.Member{with(arch, func(m *board.Member) { m.State, m.Background = "waiting (bg)", "go test ./..." })}, busy,
			[]string{"│   architect waits on a background job: go test ./..."}},
		{"background job unknown", []board.Member{with(arch, func(m *board.Member) { m.State = "waiting (bg)" })}, busy,
			[]string{"│   architect waits on a background job"}},
		{"activity", []board.Member{
			with(mgr, func(m *board.Member) { m.Activity, m.ActivitySince = "brief check A.md", now.Add(-2*time.Minute) }),
			with(arch, func(m *board.Member) {
				m.State, m.Activity, m.ActivitySince = "working", "brief check INSTSYM-architect-task.md", now.Add(-7*time.Minute)
			}),
		}, busy, []string{"│   manager running 2m: brief check A.md", "│   architect running 7m: brief check INSTSYM-architect-task.md"}},
		{"activity with no start", []board.Member{with(arch, func(m *board.Member) { m.Activity = "brief check B.md" })}, busy,
			[]string{"│   architect running: brief check B.md"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := plainBox(nowBox(board.Snapshot{Team: tc.team}, 110, now))
			want := []string{tc.first}
			want = append(want, tc.lines...)
			want = append(want, "│   start the next one from the manager pane; this board updates every second")
			if len(got) != len(want)+2 {
				t.Fatalf("the box has %d rows, want %d:\n%s", len(got), len(want)+2, strings.Join(got, "\n"))
			}
			for i, w := range want {
				if !strings.HasPrefix(got[i+1], w+" ") {
					t.Errorf("row %d = %q, want it to start with %q", i+1, got[i+1], w)
				}
			}
		})
	}
	t.Run("narrow wraps", func(t *testing.T) {
		a := with(arch, func(m *board.Member) {
			m.State, m.Activity, m.ActivitySince = "working", "brief check INSTSYM-architect-task.md", now.Add(-7*time.Minute)
		})
		got := plainBox(nowBox(board.Snapshot{Team: []board.Member{a}}, 60, now))
		want := []string{
			`╭─ now ────────────────────────────────────────────────────╮`,
			`│ ● Seats at work. No ticket runs, none is stopped, no     │`,
			`│   decision waits for you.                                │`,
			`│   architect running 7m: brief check                      │`,
			`│   INSTSYM-architect-task.md                              │`,
			`│   start the next one from the manager pane; this         │`,
			`│   board updates every second                             │`,
			`╰──────────────────────────────────────────────────────────╯`,
		}
		if !slices.Equal(got, want) {
			t.Errorf("the 60-column busy box differs\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
}
