package refresher

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
)

// goalReader answers LastGoal-shaped calls from maps by session id and records
// the transcript paths it was given.
type goalReader struct {
	goals map[string]ctxmeter.Goal
	errs  map[string]error
	paths []string
}

func newGoalReader() *goalReader {
	return &goalReader{goals: map[string]ctxmeter.Goal{}, errs: map[string]error{}}
}

func (f *goalReader) read(path string) (ctxmeter.Goal, error) {
	f.paths = append(f.paths, path)
	id := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	if err := f.errs[id]; err != nil {
		return ctxmeter.Goal{}, err
	}
	return f.goals[id], nil
}

// goalCheckPanes checks the ledger inside Deliver: when /clear is delivered,
// the goal and its session id are already stored.
type goalCheckPanes struct {
	Panes
	t    *testing.T
	l    *fakeRefreshLedger
	seat string
	sess string
	goal string
}

func (p *goalCheckPanes) Deliver(ctx context.Context, pane, text string) error {
	if text == clearText {
		if got := p.l.settings[goalKey(p.seat)]; got != p.goal {
			p.t.Errorf("goal at /clear = %q, want %q", got, p.goal)
		}
		if got := p.l.settings[goalSessionKey(p.seat)]; got != p.sess {
			p.t.Errorf("goal session at /clear = %q, want %q", got, p.sess)
		}
	}
	return p.Panes.Deliver(ctx, pane, text)
}

// failOnceDeliverPanes fails the first Deliver of text and delegates the rest.
type failOnceDeliverPanes struct {
	Panes
	text string
	err  error
	done bool
}

func (p *failOnceDeliverPanes) Deliver(ctx context.Context, pane, text string) error {
	if !p.done && text == p.text {
		p.done = true
		return p.err
	}
	return p.Panes.Deliver(ctx, pane, text)
}

// goalErrLedger fails the ReplaceSettings call that carries a seat's goal key.
type goalErrLedger struct {
	Ledger
	seat string
	err  error
}

func (l *goalErrLedger) ReplaceSettings(set map[string]string, del []string) error {
	if _, ok := set[goalKey(l.seat)]; ok {
		return l.err
	}
	return l.Ledger.ReplaceSettings(set, del)
}

// goalWriteSeen reports whether any recorded ReplaceSettings call touches a
// goal key of the seat, in set or in del.
func goalWriteSeen(calls []ledgerCall, seat string) bool {
	gk, sk := goalKey(seat), goalSessionKey(seat)
	for _, c := range calls {
		if _, ok := c.set[gk]; ok {
			return true
		}
		if _, ok := c.set[sk]; ok {
			return true
		}
		for _, k := range c.del {
			if k == gk || k == sk {
				return true
			}
		}
	}
	return false
}

// TestRefreshStoresGoalBeforeClear: an active goal with a line break in its
// condition is stored with the session id before the clear, on both seats, by
// the time /clear is delivered.
func TestRefreshStoresGoalBeforeClear(t *testing.T) {
	const condition = "ship the\nboard fix"
	for _, tc := range []struct {
		name, seat, pane, sess string
	}{
		{"manager", "manager", "m1", "sess-m"},
		{"architect", "architect", "a1", "sess-a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newRefreshRig(t)
			reader := newGoalReader()
			reader.goals[tc.sess] = ctxmeter.Goal{Condition: condition, Found: true, Active: true}
			g.r.lastGoal = reader.read
			if tc.seat == "architect" {
				g.pct[tc.sess] = 30
			}
			g.r.panes = &goalCheckPanes{Panes: g.p, t: t, l: g.l, seat: tc.seat, sess: tc.sess, goal: condition}
			g.must(g.tick())
			g.after(refreshIdleFor)
			g.must(g.tick())
			g.grace()
			g.requireSent(tc.pane, wrapText(tc.seat, 30, 1000000, "the models table"))
			g.after(time.Second)
			g.setHandoff(tc.seat, g.now())
			g.after(clearIdleFor)
			g.must(g.tick())
			g.requireState(tc.seat, "cleared")
			g.requireSent(tc.pane, wrapText(tc.seat, 30, 1000000, "the models table"), "/clear")
		})
	}
}

// TestRefreshGoalByLastRecord covers rules 3a to 3d, each with and without a
// goal stored earlier: what the ledger holds after the clear, that /clear is
// typed, the read warning only for 3d and once across ticks, and that no goal
// key is written where the rule says nothing is written.
func TestRefreshGoalByLastRecord(t *testing.T) {
	const oldGoal = "old goal\nstill waiting"
	const oldSession = "sess-old"
	active := ctxmeter.Goal{Condition: "new goal\nline two", Found: true, Active: true}
	finished := ctxmeter.Goal{Condition: "new goal", Found: true}
	noTranscript := fmt.Errorf("%w: missing", ctxmeter.ErrNoTranscript)
	readErr := fmt.Errorf("%w: damaged transcript", ctxmeter.ErrUnreadable)

	for _, tc := range []struct {
		name        string
		goal        ctxmeter.Goal
		err         error
		stored      bool
		wantGoal    string
		wantSession string
		wantWarn    bool
		wantWrite   bool
	}{
		{"a active, no stored", active, nil, false, active.Condition, "sess-m", false, true},
		{"a active, stored", active, nil, true, active.Condition, "sess-m", false, true},
		{"b found not active, no stored", finished, nil, false, "", "", false, false},
		{"b found not active, stored", finished, nil, true, "", "", false, true},
		{"c no record, no stored", ctxmeter.Goal{}, nil, false, "", "", false, false},
		{"c no record, stored", ctxmeter.Goal{}, nil, true, oldGoal, "sess-m", false, true},
		{"c no transcript, no stored", ctxmeter.Goal{}, noTranscript, false, "", "", false, false},
		{"c no transcript, stored", ctxmeter.Goal{}, noTranscript, true, oldGoal, "sess-m", false, true},
		{"d read error, no stored", ctxmeter.Goal{}, readErr, false, "", "", true, false},
		{"d read error, stored", ctxmeter.Goal{}, readErr, true, oldGoal, "sess-m", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newRefreshRig(t)
			reader := newGoalReader()
			reader.goals["sess-m"] = tc.goal
			if tc.err != nil {
				reader.errs["sess-m"] = tc.err
			}
			g.r.lastGoal = reader.read
			if tc.stored {
				g.set(goalKey("manager"), oldGoal)
				g.set(goalSessionKey("manager"), oldSession)
			}
			g.startWrap()
			g.after(time.Second)
			g.setHandoff("manager", g.now())
			g.after(clearIdleFor)

			var tickErrs []error
			if tc.wantWarn {
				// Fail the first /clear delivery so the store step runs twice.
				g.r.panes = &failOnceDeliverPanes{Panes: g.p, text: clearText, err: errors.New("clear send failed")}
				tickErrs = append(tickErrs, g.tick())
				g.must(g.tick())
			} else {
				tickErrs = append(tickErrs, g.tick())
			}

			warnText := ""
			if tc.err != nil {
				warnText = fmt.Sprintf("refresh: cannot read the goal of the manager seat: %v", tc.err)
			}
			warnings := 0
			for _, err := range tickErrs {
				if err != nil && warnText != "" && strings.Contains(err.Error(), warnText) {
					warnings++
				}
			}
			if tc.wantWarn && warnings != 1 {
				t.Errorf("warnings across ticks = %d, want 1 (errors: %v)", warnings, tickErrs)
			}
			if !tc.wantWarn && warnings != 0 {
				t.Errorf("warnings across ticks = %d, want none (errors: %v)", warnings, tickErrs)
			}
			for _, err := range tickErrs {
				if err != nil && !strings.Contains(err.Error(), warnText) {
					t.Errorf("unexpected tick error: %v", err)
				}
			}

			g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
			g.requireState("manager", "cleared")
			if got := g.get(goalKey("manager")); got != tc.wantGoal {
				t.Errorf("goal = %q, want %q", got, tc.wantGoal)
			}
			if got := g.get(goalSessionKey("manager")); got != tc.wantSession {
				t.Errorf("goal-session = %q, want %q", got, tc.wantSession)
			}
			if got := goalWriteSeen(g.l.replaces, "manager"); got != tc.wantWrite {
				t.Errorf("goal written = %v, want %v (replaces: %+v)", got, tc.wantWrite, g.l.replaces)
			}
		})
	}
}

// TestRefreshGoalStoreErrorHoldsClear: a ledger error while the goal is stored
// holds the /clear and leaves the state wrap-requested; the next tick stores
// the goal and clears.
func TestRefreshGoalStoreErrorHoldsClear(t *testing.T) {
	const condition = "ship the\nboard fix"
	g := newRefreshRig(t)
	reader := newGoalReader()
	reader.goals["sess-m"] = ctxmeter.Goal{Condition: condition, Found: true, Active: true}
	g.r.lastGoal = reader.read
	storeErr := errors.New("goal write failed")
	g.r.ledger = &goalErrLedger{Ledger: g.l, seat: "manager", err: storeErr}

	g.startWrap()
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.after(clearIdleFor)
	err := g.tick()
	want := "refresh manager seat: store goal: " + storeErr.Error()
	if err == nil || err.Error() != want {
		t.Fatalf("tick error = %v, want %q", err, want)
	}
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
	g.requireState("manager", "wrap-requested")
	if got := g.get(goalKey("manager")); got != "" {
		t.Fatalf("goal = %q after the failed store, want unset", got)
	}
	if got := g.get(goalSessionKey("manager")); got != "" {
		t.Fatalf("goal-session = %q after the failed store, want unset", got)
	}

	g.r.ledger = g.l
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
	g.requireState("manager", "cleared")
	if got := g.get(goalKey("manager")); got != condition {
		t.Fatalf("goal = %q, want %q", got, condition)
	}
	if got := g.get(goalSessionKey("manager")); got != "sess-m" {
		t.Fatalf("goal-session = %q, want sess-m", got)
	}
}

// TestRefreshPostponedClearStoresNoGoal: a draft in the input line postpones
// the clear before the goal is read, so no goal key is written and the reader
// is not called.
func TestRefreshPostponedClearStoresNoGoal(t *testing.T) {
	g := newRefreshRig(t)
	reader := newGoalReader()
	reader.goals["sess-m"] = ctxmeter.Goal{Condition: "ship the board fix", Found: true, Active: true}
	g.r.lastGoal = reader.read
	g.startWrap()
	g.p.screens["m1"] = "❯ a draft"
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.after(clearIdleFor)
	g.must(g.tick())
	if len(reader.paths) != 0 {
		t.Fatalf("goal reader paths = %v, want none", reader.paths)
	}
	if goalWriteSeen(g.l.replaces, "manager") {
		t.Fatalf("goal key written on a postponed clear: %+v", g.l.replaces)
	}
	if got := g.get(goalKey("manager")); got != "" {
		t.Fatalf("goal = %q, want unset", got)
	}
	if got := g.get(goalSessionKey("manager")); got != "" {
		t.Fatalf("goal-session = %q, want unset", got)
	}
	g.requireState("manager", "wrap-requested")
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
}

// TestClearKeepsGoalWarning: a ledger error while the goal is stored also
// carries the goal read warning once, and no /clear is typed until the next
// tick succeeds with no warning.
func TestClearKeepsGoalWarning(t *testing.T) {
	g := newRefreshRig(t)
	g.set(goalKey("manager"), "old goal")
	g.set(goalSessionKey("manager"), "sess-old")
	reader := newGoalReader()
	reader.errs["sess-m"] = fmt.Errorf("%w: damaged transcript", ctxmeter.ErrUnreadable)
	g.r.lastGoal = reader.read

	g.startWrap()
	g.after(time.Second)
	g.setHandoff("manager", g.now())
	g.after(clearIdleFor)
	g.l.replaceErr = errors.New("disk full")
	err := g.tick()
	if err == nil {
		t.Fatal("tick error = nil, want the ledger error and the goal warning")
	}
	for _, want := range []string{
		"refresh: cannot read the goal of the manager seat:",
		"refresh manager seat: store goal:",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("tick error = %q, want it to contain %q", err, want)
		}
	}
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"))
	g.requireState("manager", "wrap-requested")

	g.l.replaceErr = nil
	g.must(g.tick())
	g.requireSent("m1", wrapText("manager", 30, 1000000, "the models table"), "/clear")
	g.requireState("manager", "cleared")
}
