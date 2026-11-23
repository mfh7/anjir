package draw

import (
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The strip goldens come from the D-628 mockup's Main, Idle and Busy frames,
// through the extractor command of the BL2a brief (run 2026-11-22):
//
//	cd ~/work/anjir2-bootstrap/mockup-D628/project && for f in Main Idle Busy; do
//	python3 -I ../rows.py $f.dc.html | python3 -I -c "import sys; r=[l.rstrip('\n')[4:-1]
//	for l in sys.stdin]; a,_,b=r[0].partition(' · in sync* · clean*'); b=b.lstrip(' ');
//	print(repr(a+' '*(len(r[0])-len(a)-len(b))+b)); print(repr(r[1].rstrip()));
//	print(repr(r[-1].rstrip()))"; done
//
// Its second line is the strip of each frame, the odd-output count included.

// mainStripSnap is the mockup's Main frame: one stopped task, one working task,
// and seven tasks landed today.
func mainStripSnap() board.Snapshot {
	s := wideSnapAt("96ad306", 7*time.Second, wideNow())
	s.Groups = []board.Group{
		{Name: board.GroupNeeds, Items: []board.Item{{
			ID: "T-571", Title: "fix the retry", Tier: "reviewed", Status: "stopped",
			Line: board.Line{Kind: "escalate", Text: "verify: blocking"},
		}}},
		{Name: board.GroupWorking, Items: []board.Item{{
			ID: "T-572", Title: "add the count strip", Tier: "one-shot", Status: "working",
			Stages: []board.Stage{{Name: "write", State: board.StateDone}, {Name: "land", State: board.StateWaiting}},
		}}},
	}
	s.LandedToday = 7
	return s
}

// idleStripSnap is the mockup's Idle frame: nothing open, seven tasks landed
// today.
func idleStripSnap() board.Snapshot {
	now := time.Date(2026, 11, 22, 4, 30, 0, 0, wideZone())
	s := wideSnapAt("96ad306", 9*time.Second, now)
	s.LandedToday = 7
	return s
}

// busyStripSnap is the mockup's Busy frame: two stopped tasks, two running, one
// applying, one ready, one open decision, and the two odd marks the strip counts:
// T-570's odd and the manager's seat odd row.
func busyStripSnap() board.Snapshot {
	now := time.Date(2026, 11, 22, 4, 10, 0, 0, wideZone())
	s := wideSnapAt("9075d2b", 4*time.Second, now)
	s.Groups = []board.Group{
		{Name: board.GroupNeeds, Items: []board.Item{
			{ID: "T-566", Title: "stop one", Tier: "reviewed", Status: "stopped"},
			{ID: "T-565", Title: "stop two", Tier: "reviewed", Status: "stopped"},
		}},
		{Name: board.GroupWorking, Items: []board.Item{
			{ID: "T-569", Title: "run one", Tier: "one-shot", Status: "working", Stages: []board.Stage{{Name: "land", State: board.StateWaiting}}},
			{ID: "T-570", Title: "run two", Tier: "one-shot", Status: "working", Stages: []board.Stage{{Name: "land", State: board.StateWaiting}},
				Odd: board.OddMark{Pane: "w8:p1AC", Kind: "O2", What: "cycling screen", Interrupted: true}},
			{ID: "T-562", Title: "apply one", Tier: "one-shot", Status: "working", Stages: []board.Stage{{Name: "land", State: board.StateActive}}},
		}},
		{Name: board.GroupReady, Items: []board.Item{
			{ID: "T-567", Title: "ready one", Tier: "one-shot", Status: "ready"},
		}},
	}
	s.Questions = []string{"D-614 pick the board font"}
	s.SeatOdd = []board.SeatOdd{
		{Seat: "manager", Pane: "w8:p1", Kind: "O3", What: "frozen behind a timer", Outcome: "frozen screen: notice only"},
	}
	return s
}

// stripLine is line n of a plain frame of s.
func stripLine(s board.Snapshot, n, width, height int, now time.Time) string {
	return strings.Split(Render(s, width, height, now, false), "\n")[n]
}

// TestWideStripMatchesMockup: the second line of the Main, Idle and Busy frames
// is the mockup's strip, the odd-output count included.
func TestWideStripMatchesMockup(t *testing.T) {
	cases := []struct {
		name          string
		s             board.Snapshot
		width, height int
		now           time.Time
		want          string
	}{
		{"main", mainStripSnap(), 110, 37, wideNow(),
			" NEEDS YOU 1    ▸ 1 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output   ✓ 7 landed today"},
		{"idle", idleStripSnap(), 110, 26, time.Date(2026, 11, 22, 4, 30, 0, 0, wideZone()),
			" NOTHING OPEN    ▸ 0 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output   ✓ 7 landed today"},
		{"busy", busyStripSnap(), 110, 52, time.Date(2026, 11, 22, 4, 10, 0, 0, wideZone()),
			" NEEDS YOU 3    ▸ 2 running   ↻ 1 applying   ◆ 1 ready   ? 1 open decision   ◎ 2 odd output"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := stripLine(c.s, 1, c.width, c.height, c.now); got != c.want {
				t.Errorf("strip line\n got: %q\nwant: %q", got, c.want)
			}
		})
	}
}

// TestWideStripCounts: the label and every count of the strip, one case each.
func TestWideStripCounts(t *testing.T) {
	const (
		noStrip = " NOTHING OPEN    ▸ 0 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output"
	)
	withNeeds := board.Snapshot{Repo: "/r/x"}
	withNeeds.Groups = []board.Group{{Name: board.GroupNeeds, Items: []board.Item{
		{ID: "T-1", Status: "stopped"},
		{ID: "T-2", Status: "open", Line: board.Line{Kind: "api-block", Text: "usage limit"}},
	}}}
	withNeeds.Questions = []string{"D-1 a", "D-2 b"}

	applying := board.Snapshot{Repo: "/r/x"}
	applying.Groups = []board.Group{{Name: board.GroupWorking, Items: []board.Item{
		{ID: "T-1", Status: "working", Stages: []board.Stage{{Name: "write", State: board.StateDone}, {Name: "land", State: board.StateActive}}},
		{ID: "T-2", Status: "working", Stages: []board.Stage{{Name: "write", State: board.StateActive}}},
	}}}

	decision := board.Snapshot{Repo: "/r/x"}
	decision.Questions = []string{"D-1 a"}

	working := board.Snapshot{Repo: "/r/x"}
	working.Groups = []board.Group{{Name: board.GroupWorking, Items: []board.Item{{ID: "T-1", Status: "working"}}}}

	ready := board.Snapshot{Repo: "/r/x"}
	ready.Groups = []board.Group{{Name: board.GroupReady, Items: []board.Item{{ID: "T-1", Status: "ready"}}}}

	empty := board.Snapshot{Repo: "/r/x", Empty: true}
	failed := board.Snapshot{Repo: "/r/x", Err: "database is locked"}

	landed := board.Snapshot{Repo: "/r/x"}
	landed.LandedToday = 3

	for _, tc := range []struct {
		name string
		s    board.Snapshot
		line int
		want string
	}{
		{"stopped, api-blocked and two decisions", withNeeds, 1,
			" NEEDS YOU 4    ▸ 0 running   ◆ 0 ready   ? 2 open decisions   ◎ 0 odd output"},
		{"running and applying", applying, 1,
			" NEEDS YOU 0    ▸ 1 running   ↻ 1 applying   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output"},
		{"one decision", decision, 1,
			" NEEDS YOU 1    ▸ 0 running   ◆ 0 ready   ? 1 open decision   ◎ 0 odd output"},
		{"nothing waits, one running", working, 1,
			" NEEDS YOU 0    ▸ 1 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output"},
		{"nothing waits, one ready", ready, 1,
			" NEEDS YOU 0    ▸ 0 running   ◆ 1 ready   ? 0 open decisions   ◎ 0 odd output"},
		{"one seat wait", waitSnapshot(false), 1,
			" NEEDS YOU 1    ▸ 0 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output"},
		{"nothing open", board.Snapshot{Repo: "/r/x"}, 1, noStrip},
		{"nothing open, three landed", landed, 1,
			noStrip + "   ✓ 3 landed today"},
		{"empty ledger message first", empty, 1, "no anjir2 tasks yet in /r/x"},
		{"empty ledger strip below the message", empty, 2, noStrip},
		{"read error first", failed, 1, "error: database is locked"},
		{"read error strip below the error", failed, 2, noStrip},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := stripLine(tc.s, tc.line, 110, 40, wideNow()); got != tc.want {
				t.Errorf("line %d\n got: %q\nwant: %q", tc.line, got, tc.want)
			}
		})
	}
}

// TestWideStripColorExact: the strip carries the G9 styles piece by piece, and
// its plain text is the plain strip.
func TestWideStripColorExact(t *testing.T) {
	colored := func(s board.Snapshot, width, height int, now time.Time) string {
		return strings.Split(Render(s, width, height, now, true), "\n")[1]
	}
	main := colored(mainStripSnap(), 110, 37, wideNow())
	wantMain := "\x1b[1;7;31m NEEDS YOU 1 \x1b[0m" +
		"   " + "\x1b[1;36m▸ 1 running\x1b[0m" +
		"   " + "\x1b[2m◆ 0 ready\x1b[0m" +
		"   " + "\x1b[2m? 0 open decisions\x1b[0m" +
		"   " + "\x1b[2m◎ 0 odd output\x1b[0m" +
		"   " + "\x1b[32m✓ 7 landed today\x1b[0m"
	if main != wantMain {
		t.Errorf("Main strip\n got: %q\nwant: %q", main, wantMain)
	}
	idle := colored(idleStripSnap(), 110, 26, wideNow())
	if !strings.HasPrefix(idle, "\x1b[1;7;32m NOTHING OPEN \x1b[0m") {
		t.Errorf("Idle label is not reverse green: %q", idle)
	}
	if !strings.Contains(idle, "\x1b[2m▸ 0 running\x1b[0m") {
		t.Errorf("Idle running count is not dim: %q", idle)
	}
	busy := colored(busyStripSnap(), 110, 52, wideNow())
	for _, want := range []string{
		"\x1b[1;36m↻ 1 applying\x1b[0m",
		"\x1b[1;33m◆ 1 ready\x1b[0m",
		"\x1b[1;31m? 1 open decision\x1b[0m",
		"\x1b[1;33m◎ 2 odd output\x1b[0m",
	} {
		if !strings.Contains(busy, want) {
			t.Errorf("Busy strip lacks %q: %q", want, busy)
		}
	}
	zero := board.Snapshot{Repo: "/r/x"}
	zero.Groups = []board.Group{{Name: board.GroupWorking, Items: []board.Item{{ID: "T-1", Status: "working"}}}}
	zeroLine := colored(zero, 110, 40, wideNow())
	if !strings.HasPrefix(zeroLine, "\x1b[2m NEEDS YOU 0 \x1b[0m") {
		t.Errorf("zero label is not dim: %q", zeroLine)
	}
	if strings.Contains(zeroLine, "\x1b[1;7;31m") {
		t.Errorf("zero label is reverse red: %q", zeroLine)
	}
	for _, tc := range []struct {
		name          string
		s             board.Snapshot
		width, height int
		now           time.Time
	}{
		{"main", mainStripSnap(), 110, 37, wideNow()},
		{"idle", idleStripSnap(), 110, 26, wideNow()},
		{"busy", busyStripSnap(), 110, 52, wideNow()},
		{"zero", zero, 110, 40, wideNow()},
	} {
		plain := stripLine(tc.s, 1, tc.width, tc.height, tc.now)
		if got := sgrRE.ReplaceAllString(colored(tc.s, tc.width, tc.height, tc.now), ""); got != plain {
			t.Errorf("%s: plain text of the coloured strip\n got: %q\nwant: %q", tc.name, got, plain)
		}
	}
}

// stripStep is one width range of the fit table: the widest pane that still
// draws text.
type stripStep struct {
	to   int
	text string
}

// TestWideStripFits: from 61 to 109 cells the strip is at most width-1 cells and
// starts with its label; whole counts drop from the right end.
func TestWideStripFits(t *testing.T) {
	cases := []struct {
		name   string
		s      board.Snapshot
		height int
		label  string
		steps  []stripStep
	}{
		{
			name: "main", s: mainStripSnap(), height: 37, label: " NEEDS YOU 1 ",
			steps: []stripStep{
				{77, " NEEDS YOU 1    ▸ 1 running   ◆ 0 ready   ? 0 open decisions"},
				{96, " NEEDS YOU 1    ▸ 1 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output"},
				{110, " NEEDS YOU 1    ▸ 1 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output   ✓ 7 landed today"},
			},
		},
		{
			name: "idle", s: idleStripSnap(), height: 26, label: " NOTHING OPEN ",
			steps: []stripStep{
				{61, " NOTHING OPEN    ▸ 0 running   ◆ 0 ready"},
				{78, " NOTHING OPEN    ▸ 0 running   ◆ 0 ready   ? 0 open decisions"},
				{97, " NOTHING OPEN    ▸ 0 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output"},
				{110, " NOTHING OPEN    ▸ 0 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output   ✓ 7 landed today"},
			},
		},
		{
			name: "busy", s: busyStripSnap(), height: 52, label: " NEEDS YOU 3 ",
			steps: []stripStep{
				{74, " NEEDS YOU 3    ▸ 2 running   ↻ 1 applying   ◆ 1 ready"},
				{91, " NEEDS YOU 3    ▸ 2 running   ↻ 1 applying   ◆ 1 ready   ? 1 open decision"},
				{110, " NEEDS YOU 3    ▸ 2 running   ↻ 1 applying   ◆ 1 ready   ? 1 open decision   ◎ 2 odd output"},
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for w := 61; w <= 109; w++ {
				line := stripLine(c.s, 1, w, c.height, wideNow())
				if n := Cells(line); n > w-1 {
					t.Fatalf("width %d: strip is %d cells: %q", w, n, line)
				}
				if !strings.HasPrefix(line, c.label) {
					t.Fatalf("width %d: strip does not start with the label: %q", w, line)
				}
				var want string
				for _, st := range c.steps {
					if w <= st.to {
						want = st.text
						break
					}
				}
				if line != want {
					t.Errorf("width %d\n got: %q\nwant: %q", w, line, want)
				}
			}
		})
	}
}
