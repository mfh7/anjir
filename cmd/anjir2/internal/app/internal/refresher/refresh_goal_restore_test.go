package refresher

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
)

// goalTypedCheckPanes checks inside Deliver that goal-typed is already in the
// ledger when the /goal line is typed.
type goalTypedCheckPanes struct {
	Panes
	t    *testing.T
	l    *fakeRefreshLedger
	seat string
}

func (p *goalTypedCheckPanes) Deliver(ctx context.Context, pane, text string) error {
	if strings.HasPrefix(text, "/goal ") && p.l.settings[goalTypedKey(p.seat)] == "" {
		p.t.Errorf("goal-typed not stored when %q was typed", text)
	}
	return p.Panes.Deliver(ctx, pane, text)
}

// goalDeliverCount counts the Deliver calls that carry a /goal line.
type goalDeliverCount struct {
	Panes
	n int
}

func (p *goalDeliverCount) Deliver(ctx context.Context, pane, text string) error {
	if strings.HasPrefix(text, "/goal ") {
		p.n++
	}
	return p.Panes.Deliver(ctx, pane, text)
}

// failGoalTypedLedger fails to store the goal-typed marker and delegates the
// rest to the wrapped ledger.
type failGoalTypedLedger struct {
	*fakeRefreshLedger
	seat string
	err  error
}

func (l failGoalTypedLedger) SetSetting(key, value string) error {
	if key == goalTypedKey(l.seat) {
		return l.err
	}
	return l.fakeRefreshLedger.SetSetting(key, value)
}

// restoreState brings one seat to the restore state: an active goal stored by
// a real clear, the hook's confirmation for that seat, and one tick that typed
// the continue prompt. The pane keeps the old session id; each test sets the
// new one itself.
func restoreState(t *testing.T, seat, condition string) (g *refreshRig, reader *goalReader, pane, oldSess string) {
	t.Helper()
	pane, oldSess = "m1", "sess-m"
	if seat == "architect" {
		pane, oldSess = "a1", "sess-a"
	}
	g = newRefreshRig(t)
	g.pct[oldSess] = 30
	reader = newGoalReader()
	reader.goals[oldSess] = ctxmeter.Goal{Condition: condition, Found: true, Active: true}
	g.r.lastGoal = reader.read
	g.must(g.tick())
	g.after(refreshIdleFor)
	g.must(g.tick())
	g.grace()
	g.after(time.Second)
	g.setHandoff(seat, g.now())
	g.after(clearIdleFor)
	g.must(g.tick())
	g.requireState(seat, "cleared")
	clearAt := g.now()
	g.set(ConfirmedKey(seat), ts(clearAt.Add(time.Second)))
	g.must(g.tick())
	g.requireSent(pane, wrapText(seat, 30, 1000000, "the models table"), "/clear", continueTextFor(seat, seat, testSeats.Language, ""))
	return g, reader, pane, oldSess
}

// requireGoalState checks the four goal keys of a seat.
func requireGoalState(t *testing.T, g *refreshRig, seat, goal, session, typed, lost string) {
	t.Helper()
	for _, c := range []struct{ name, key, want string }{
		{"goal", goalKey(seat), goal},
		{"goal-session", goalSessionKey(seat), session},
		{"goal-typed", goalTypedKey(seat), typed},
		{"goal-lost", goalLostKey(seat), lost},
	} {
		if got := g.get(c.key); got != c.want {
			t.Errorf("%s = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestRestoreGoalTypesOnce: both seats store a goal at the clear, take the
// continue prompt on one tick, wait while the old session id remains, then type
// exactly one /goal line with goal-typed already stored; further ticks type
// nothing, and an active record after goalConfirmWait removes the three keys
// with no notification ever sent.
func TestRestoreGoalTypesOnce(t *testing.T) {
	const condition = "ship the board fix"
	for _, tc := range []struct{ name, seat, pane, oldSess, newSess string }{
		{"manager", "manager", "m1", "sess-m", "sess-m2"},
		{"architect", "architect", "a1", "sess-a", "sess-a2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, reader, pane, oldSess := restoreState(t, tc.seat, condition)
			base := []string{wrapText(tc.seat, 30, 1000000, "the models table"), "/clear", continueTextFor(tc.seat, tc.seat, testSeats.Language, "")}
			g.requireSent(pane, base...)
			requireGoalState(t, g, tc.seat, condition, oldSess, "", "")

			// The pane still answers the old session id: nothing is typed.
			g.after(time.Minute)
			g.must(g.tick())
			g.requireSent(pane, base...)
			requireGoalState(t, g, tc.seat, condition, oldSess, "", "")

			// The new session gets one /goal line, after goal-typed is stored.
			g.p.sessions[pane] = withSessionID(g.p.sessions[pane], tc.newSess)
			g.r.panes = &goalTypedCheckPanes{Panes: g.p, t: t, l: g.l, seat: tc.seat}
			typedAt := g.now()
			g.must(g.tick())
			g.requireSent(pane, append(base, "/goal "+condition)...)
			requireGoalState(t, g, tc.seat, condition, oldSess, ts(typedAt), "")
			if len(g.p.notes) != 0 || g.p.noteTries != 0 {
				t.Fatalf("notifications = %+v (tries %d), want none", g.p.notes, g.p.noteTries)
			}

			// A record before goalConfirmWait changes nothing.
			reader.goals[tc.newSess] = ctxmeter.Goal{Condition: "typed goal", Found: true, Active: true}
			g.after(goalConfirmWait - time.Second)
			g.must(g.tick())
			g.requireSent(pane, append(base, "/goal "+condition)...)
			requireGoalState(t, g, tc.seat, condition, oldSess, ts(typedAt), "")
			if len(g.p.notes) != 0 || g.p.noteTries != 0 {
				t.Fatalf("notifications = %+v (tries %d), want none", g.p.notes, g.p.noteTries)
			}

			// After the wait, the active record removes the three keys.
			g.after(time.Second)
			g.must(g.tick())
			g.requireSent(pane, append(base, "/goal "+condition)...)
			requireGoalState(t, g, tc.seat, "", "", "", "")
			if len(g.p.notes) != 0 || g.p.noteTries != 0 {
				t.Fatalf("notifications = %+v (tries %d), want none", g.p.notes, g.p.noteTries)
			}
		})
	}
}

// TestRestoreGoalUserActed: a goal record in the new transcript, active or
// not, means the user acted there: the three keys are removed, nothing is
// typed and no notification is sent.
func TestRestoreGoalUserActed(t *testing.T) {
	for _, tc := range []struct {
		name string
		goal ctxmeter.Goal
	}{
		{"active", ctxmeter.Goal{Condition: "user goal", Found: true, Active: true}},
		{"not active", ctxmeter.Goal{Condition: "user goal", Found: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, reader, pane, _ := restoreState(t, "manager", "ship the board fix")
			g.p.sessions[pane] = withSessionID(g.p.sessions[pane], "sess-m2")
			reader.goals["sess-m2"] = tc.goal
			g.must(g.tick())
			g.requireSent(pane, wrapText("manager", 30, 1000000, "the models table"), "/clear", continueTextFor("manager", "manager", testSeats.Language, ""))
			requireGoalState(t, g, "manager", "", "", "", "")
			if len(g.p.notes) != 0 || g.p.noteTries != 0 {
				t.Fatalf("notifications = %+v (tries %d), want none", g.p.notes, g.p.noteTries)
			}
		})
	}
}

// TestRestoreGoalLost covers rule 4's losses and rule 5: the condition goes to
// goal-lost whole, the three keys are gone, the user gets one notification
// naming the get command and none on later ticks, and /goal reaches Deliver
// exactly once the rows that type before the loss.
func TestRestoreGoalLost(t *testing.T) {
	longCondition := strings.Repeat("é", 150) + "\n" + strings.Repeat("文", 100)
	longShown := strings.Repeat("é", 150) + " " + strings.Repeat("文", 49)
	for _, tc := range []struct {
		name             string
		condition        string
		shown            string
		unreadableBefore bool
		unreadableAfter  bool
		deliverErr       bool
		typed            bool
	}{
		{"line break and multibyte over 200 runes", longCondition, longShown, false, false, false, false},
		{"escape", "escape \x1b here", "escape   here", false, false, false, false},
		{"unreadable before typing", "ship the board fix", "ship the board fix", true, false, false, false},
		{"unreadable after typing", "ship the board fix", "ship the board fix", false, true, false, true},
		{"no record after one minute", "ship the board fix", "ship the board fix", false, false, false, true},
		{"deliver error", "ship the board fix", "ship the board fix", false, false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, reader, pane, _ := restoreState(t, "manager", tc.condition)
			const newSess = "sess-m2"
			g.p.sessions[pane] = withSessionID(g.p.sessions[pane], newSess)
			count := &goalDeliverCount{Panes: g.p}
			if tc.deliverErr {
				count.Panes = &failOnceDeliverPanes{Panes: g.p, text: "/goal " + tc.condition, err: errors.New("pane gone")}
			}
			g.r.panes = count
			if tc.unreadableBefore {
				reader.errs[newSess] = fmt.Errorf("%w: damaged transcript", ctxmeter.ErrUnreadable)
			}
			base := []string{wrapText("manager", 30, 1000000, "the models table"), "/clear", continueTextFor("manager", "manager", testSeats.Language, "")}
			if tc.typed {
				err := g.tick()
				if tc.deliverErr {
					want := "refresh manager seat: /goal: pane gone"
					if err == nil || err.Error() != want {
						t.Fatalf("tick error = %v, want %q", err, want)
					}
				} else {
					g.must(err)
				}
				if tc.unreadableAfter {
					reader.errs[newSess] = fmt.Errorf("%w: damaged transcript", ctxmeter.ErrUnreadable)
				}
				g.after(goalConfirmWait)
				g.must(g.tick())
			} else {
				g.must(g.tick())
			}

			requireGoalState(t, g, "manager", "", "", "", tc.condition)
			if len(g.p.notes) != 1 {
				t.Fatalf("notifications = %+v, want one", g.p.notes)
			}
			note := g.p.notes[0]
			if note.title != "anjir2: manager goal not restored" {
				t.Errorf("title = %q, want %q", note.title, "anjir2: manager goal not restored")
			}
			if !strings.Contains(note.body, tc.shown) {
				t.Errorf("body = %q, want it to hold %q", note.body, tc.shown)
			}
			if !strings.Contains(note.body, "anjir2 get refresh.manager.goal-lost") {
				t.Errorf("body = %q, want the get command", note.body)
			}
			if got := count.n; got != map[bool]int{false: 0, true: 1}[tc.typed] {
				t.Errorf("/goal Deliver calls = %d, want %d", got, map[bool]int{false: 0, true: 1}[tc.typed])
			}
			wantSent := base
			if tc.typed && !tc.deliverErr {
				wantSent = append(append([]string{}, base...), "/goal "+tc.condition)
			}
			g.requireSent(pane, wantSent...)

			// No repeat on later ticks.
			for i := 0; i < 2; i++ {
				g.after(time.Minute)
				g.must(g.tick())
			}
			if len(g.p.notes) != 1 || g.p.noteTries != 1 {
				t.Errorf("notifications after later ticks = %+v (tries %d), want one", g.p.notes, g.p.noteTries)
			}
			if got := count.n; got != map[bool]int{false: 0, true: 1}[tc.typed] {
				t.Errorf("/goal Deliver calls after later ticks = %d, want %d", got, map[bool]int{false: 0, true: 1}[tc.typed])
			}
		})
	}
}

// TestRestoreGoalWaitsForInputLine: a draft in the input line blocks the goal
// without storing goal-typed; once the line is clear the goal is typed.
func TestRestoreGoalWaitsForInputLine(t *testing.T) {
	g, _, pane, _ := restoreState(t, "manager", "ship the board fix")
	g.p.sessions[pane] = withSessionID(g.p.sessions[pane], "sess-m2")
	base := []string{wrapText("manager", 30, 1000000, "the models table"), "/clear", continueTextFor("manager", "manager", testSeats.Language, "")}
	g.p.screens["m1"] = "❯ a draft"
	g.must(g.tick())
	g.requireSent(pane, base...)
	requireGoalState(t, g, "manager", "ship the board fix", "sess-m", "", "")

	g.p.screens["m1"] = "❯"
	g.must(g.tick())
	g.requireSent(pane, append(base, "/goal ship the board fix")...)
	requireGoalState(t, g, "manager", "ship the board fix", "sess-m", ts(g.now()), "")
	if len(g.p.notes) != 0 || g.p.noteTries != 0 {
		t.Fatalf("notifications = %+v (tries %d), want none", g.p.notes, g.p.noteTries)
	}
}

// TestRestoreGoalLedgerError: a failed write of goal-typed returns the restore
// goal error and types nothing; the next tick types the goal once the failure
// is gone.
func TestRestoreGoalLedgerError(t *testing.T) {
	g, _, pane, _ := restoreState(t, "manager", "ship the board fix")
	g.p.sessions[pane] = withSessionID(g.p.sessions[pane], "sess-m2")
	base := []string{wrapText("manager", 30, 1000000, "the models table"), "/clear", continueTextFor("manager", "manager", testSeats.Language, "")}
	fakeErr := errors.New("disk full")
	g.r.ledger = failGoalTypedLedger{fakeRefreshLedger: g.l, seat: "manager", err: fakeErr}
	err := g.tick()
	want := "refresh manager seat: restore goal: " + fakeErr.Error()
	if err == nil || err.Error() != want {
		t.Fatalf("tick error = %v, want %q", err, want)
	}
	g.requireSent(pane, base...)
	requireGoalState(t, g, "manager", "ship the board fix", "sess-m", "", "")

	g.r.ledger = g.l
	g.must(g.tick())
	g.requireSent(pane, append(base, "/goal ship the board fix")...)
	requireGoalState(t, g, "manager", "ship the board fix", "sess-m", ts(g.now()), "")
	if len(g.p.notes) != 0 || g.p.noteTries != 0 {
		t.Fatalf("notifications = %+v (tries %d), want none", g.p.notes, g.p.noteTries)
	}
}
