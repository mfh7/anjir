package loop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/dialog"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/decide"
)

const mdPane = "w1:p1"

var mdT0 = time.Date(2026, 11, 13, 20, 0, 0, 0, time.UTC)

// countingDecider answers with a fixed choice and counts its calls.
type countingDecider struct {
	choice   string
	answered bool
	err      error
	calls    int
}

func (d *countingDecider) Name() string { return "fake" }

func (d *countingDecider) Decide(context.Context, decide.Question) (decide.Answer, bool, error) {
	d.calls++
	return decide.Answer{Choice: d.choice, Source: "fake"}, d.answered, d.err
}

// mdDialog is the dialog the observer builds from a harmless blue/green tail.
func mdDialog(tail string) *ManagerDialog {
	return &ManagerDialog{Pane: mdPane, Question: dialog.FromTail(tail, "")}
}

const harmlessTail = "Which colour should the banner be?\n1. Blue\n2. Green"

func newMDExec(chain decide.Chain) (*Executor, *fakeRecorder, *fakeSender) {
	rec, sender := &fakeRecorder{}, &fakeSender{}
	return &Executor{Sender: sender, Recorder: rec, Chain: chain}, rec, sender
}

func oneDecider(d *countingDecider) decide.Chain { return decide.Chain{Deciders: []decide.Decider{d}} }

func apply(t *testing.T, e *Executor, at time.Time, md *ManagerDialog) {
	t.Helper()
	if err := e.ApplyManagerDialog(context.Background(), at, md); err != nil {
		t.Fatalf("ApplyManagerDialog: %v", err)
	}
}

func assertEvents(t *testing.T, rec *fakeRecorder, prefixes ...string) {
	t.Helper()
	if len(rec.events) != len(prefixes) {
		t.Fatalf("events = %+v, want %d", rec.events, len(prefixes))
	}
	for i, p := range prefixes {
		ev := rec.events[i]
		if ev.task != "" || ev.kind != "watchdog" || !strings.HasPrefix(ev.line, p) {
			t.Fatalf("event %d = %+v, want a taskless watchdog event starting %q", i, ev, p)
		}
	}
}

func assertKeys(t *testing.T, s *fakeSender, want ...string) {
	t.Helper()
	var got []string
	for _, k := range s.keys {
		if k.pane != mdPane {
			t.Fatalf("keys sent to %q, want %q", k.pane, mdPane)
		}
		got = append(got, k.keys...)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("keys = %v, want %v", got, want)
	}
}

func TestManagerDialogAnsweredAfterGrace(t *testing.T) {
	d := &countingDecider{choice: "Blue", answered: true}
	e, rec, s := newMDExec(oneDecider(d))
	apply(t, e, mdT0, mdDialog(harmlessTail))
	apply(t, e, mdT0.Add(90*time.Second), mdDialog(harmlessTail))
	assertEvents(t, rec)
	assertKeys(t, s)
	apply(t, e, mdT0.Add(120*time.Second), mdDialog(harmlessTail))
	assertEvents(t, rec, "manager dialog answered by fake: option 1 (")
	assertKeys(t, s, "1")
}

func TestManagerDialogSecondOptionDigit(t *testing.T) {
	d := &countingDecider{choice: "Green", answered: true}
	e, _, s := newMDExec(oneDecider(d))
	apply(t, e, mdT0, mdDialog(harmlessTail))
	apply(t, e, mdT0.Add(managerDialogGrace), mdDialog(harmlessTail))
	assertKeys(t, s, "2")
}

func TestManagerDialogGateHitsGoToTheUser(t *testing.T) {
	words := []string{"delete", "install", "push", "merge", "force-push", "remove", "rm", "uninstall", "publish", "release",
		"force", "tag", "public", "github", "repository", "remote", "revoke", "token", "rename"}
	for _, w := range words {
		t.Run(w, func(t *testing.T) {
			d := &countingDecider{choice: "Blue", answered: true}
			e, rec, s := newMDExec(oneDecider(d))
			tail := fmt.Sprintf("May I %s it?\n1. Blue\n2. Green", w)
			apply(t, e, mdT0, mdDialog(tail))
			apply(t, e, mdT0.Add(time.Hour), mdDialog(tail))
			assertEvents(t, rec, "manager dialog: needs the user (forbidden word")
			assertKeys(t, s)
			if d.calls != 0 {
				t.Fatalf("decider called %d times, want 0 (the gate runs first)", d.calls)
			}
		})
	}
}

func TestManagerDialogPermissionGoesToTheUser(t *testing.T) {
	d := &countingDecider{choice: "Yes", answered: true}
	e, rec, s := newMDExec(oneDecider(d))
	tail := "Bash command\n  ls\nDo you want to proceed?\n1. Yes\n2. No"
	apply(t, e, mdT0, mdDialog(tail))
	apply(t, e, mdT0.Add(time.Hour), mdDialog(tail))
	assertEvents(t, rec, "manager dialog: needs the user (permission prompt)")
	assertKeys(t, s)
	if d.calls != 0 {
		t.Fatalf("decider called %d times, want 0", d.calls)
	}
}

func TestManagerDialogUnreadableGoesToTheUser(t *testing.T) {
	for name, tc := range map[string]struct {
		md     *ManagerDialog
		reason string
	}{
		"empty tail":       {mdDialog(""), "dialog not readable"},
		"no options":       {mdDialog("Which colour should the banner be?"), "dialog not readable"},
		"tail read failed": {&ManagerDialog{Pane: mdPane, ReadErr: "boom"}, "pane tail unreadable"},
	} {
		t.Run(name, func(t *testing.T) {
			d := &countingDecider{choice: "Blue", answered: true}
			e, rec, s := newMDExec(oneDecider(d))
			apply(t, e, mdT0, tc.md)
			apply(t, e, mdT0.Add(time.Hour), tc.md)
			assertEvents(t, rec, "manager dialog: needs the user ("+tc.reason+")")
			assertKeys(t, s)
			if d.calls != 0 {
				t.Fatalf("decider called %d times, want 0", d.calls)
			}
		})
	}
}

func TestManagerDialogNoAnswerIsAtOnce(t *testing.T) {
	for name, chain := range map[string]decide.Chain{
		"not answered":   oneDecider(&countingDecider{}),
		"chain error":    oneDecider(&countingDecider{err: errors.New("down")}),
		"decider panics": {Deciders: []decide.Decider{panicDecider{}}},
		"no chain":       {},
		"below threshold": {Threshold: 0.9, Deciders: []decide.Decider{
			&probDecider{p: 0.5}}},
		"choice not an option": oneDecider(&countingDecider{choice: "Purple", answered: true}),
	} {
		t.Run(name, func(t *testing.T) {
			e, rec, s := newMDExec(chain)
			apply(t, e, mdT0, mdDialog(harmlessTail))
			apply(t, e, mdT0.Add(time.Hour), mdDialog(harmlessTail))
			assertEvents(t, rec, "manager dialog: needs the user (")
			assertKeys(t, s)
		})
	}
}

// probDecider answers with a typed probability.
type probDecider struct{ p float64 }

func (probDecider) Name() string { return "prob" }
func (d probDecider) Decide(context.Context, decide.Question) (decide.Answer, bool, error) {
	return decide.Answer{Choice: "Blue", Source: "prob", Probability: &d.p}, true, nil
}

func TestManagerDialogOptionAboveNineTypesNothing(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("Pick a colour\n")
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&sb, "%d. c%d\n", i, i)
	}
	d := &countingDecider{choice: "c10", answered: true}
	e, rec, s := newMDExec(oneDecider(d))
	apply(t, e, mdT0, mdDialog(sb.String()))
	apply(t, e, mdT0.Add(time.Hour), mdDialog(sb.String()))
	assertEvents(t, rec, "manager dialog: needs the user (option 10 is above 9")
	assertKeys(t, s)
}

func TestManagerDialogOncePerDialog(t *testing.T) {
	d := &countingDecider{choice: "Blue", answered: true}
	e, rec, s := newMDExec(oneDecider(d))
	// Three ticks: the first starts the clock, the third reaches the grace.
	for _, at := range []time.Duration{0, time.Minute, 2 * time.Minute} {
		apply(t, e, mdT0.Add(at), mdDialog(harmlessTail))
	}
	assertEvents(t, rec, "manager dialog answered by fake: option 1 (")
	assertKeys(t, s, "1")
	// The dialog is still there: one event, no second key, then silence.
	for _, at := range []time.Duration{3, 4, 10} {
		apply(t, e, mdT0.Add(at*time.Minute), mdDialog(harmlessTail))
	}
	assertEvents(t, rec, "manager dialog answered by fake: option 1 (", "manager dialog: still present after the answer")
	assertKeys(t, s, "1")
	if d.calls != 1 {
		t.Fatalf("decider called %d times, want 1 for the whole dialog", d.calls)
	}
}

func TestManagerDialogThreeTicksGiveOneEventAndOneKey(t *testing.T) {
	e, rec, s := newMDExec(oneDecider(&countingDecider{}))
	for i := 0; i < 3; i++ {
		apply(t, e, mdT0.Add(time.Duration(i)*time.Minute), mdDialog("Run git push?\n1. Yes\n2. No"))
	}
	assertEvents(t, rec, "manager dialog: needs the user (")
	assertKeys(t, s)

	e2, rec2, s2 := newMDExec(oneDecider(&countingDecider{choice: "Blue", answered: true}))
	apply(t, e2, mdT0, mdDialog(harmlessTail))
	apply(t, e2, mdT0.Add(2*time.Minute), mdDialog(harmlessTail))
	apply(t, e2, mdT0.Add(3*time.Minute), mdDialog(harmlessTail))
	if n := len(rec2.events); n != 2 {
		t.Fatalf("events = %d, want the answer and one still-present", n)
	}
	assertKeys(t, s2, "1")
}

func TestManagerDialogNewEpisodeAfterLeavingBlocked(t *testing.T) {
	e, rec, s := newMDExec(oneDecider(&countingDecider{choice: "Blue", answered: true}))
	apply(t, e, mdT0, mdDialog("Run git push?\n1. Yes\n2. No"))
	apply(t, e, mdT0.Add(time.Minute), nil)
	apply(t, e, mdT0.Add(2*time.Minute), mdDialog("Run git push?\n1. Yes\n2. No"))
	assertEvents(t, rec, "manager dialog: needs the user (", "manager dialog: needs the user (")
	assertKeys(t, s)
}

func TestManagerDialogChangeRestartsTheClock(t *testing.T) {
	d := &countingDecider{choice: "Blue", answered: true}
	e, rec, s := newMDExec(oneDecider(d))
	other := "Which size should the banner be?\n1. Blue\n2. Green"
	apply(t, e, mdT0, mdDialog(harmlessTail))
	apply(t, e, mdT0.Add(100*time.Second), mdDialog(other))
	apply(t, e, mdT0.Add(190*time.Second), mdDialog(other))
	assertEvents(t, rec)
	assertKeys(t, s)
	apply(t, e, mdT0.Add(220*time.Second), mdDialog(other))
	assertEvents(t, rec, "manager dialog answered by fake: option 1 (")
	assertKeys(t, s, "1")
}

func TestManagerDialogLeavingBlockedRestartsTheClock(t *testing.T) {
	e, rec, s := newMDExec(oneDecider(&countingDecider{choice: "Blue", answered: true}))
	apply(t, e, mdT0, mdDialog(harmlessTail))
	apply(t, e, mdT0.Add(100*time.Second), nil)
	apply(t, e, mdT0.Add(110*time.Second), mdDialog(harmlessTail))
	apply(t, e, mdT0.Add(200*time.Second), mdDialog(harmlessTail))
	assertEvents(t, rec)
	assertKeys(t, s)
	apply(t, e, mdT0.Add(230*time.Second), mdDialog(harmlessTail))
	assertKeys(t, s, "1")
}

func TestManagerDialogDryRunTypesNothing(t *testing.T) {
	e, rec, s := newMDExec(oneDecider(&countingDecider{choice: "Blue", answered: true}))
	e.DryRun = true
	apply(t, e, mdT0, mdDialog(harmlessTail))
	apply(t, e, mdT0.Add(3*time.Minute), mdDialog(harmlessTail))
	apply(t, e, mdT0.Add(4*time.Minute), mdDialog(harmlessTail))
	assertEvents(t, rec, "manager dialog answered by fake: option 1 (")
	if !strings.Contains(rec.events[0].line, watchdog.DryRunMarker) {
		t.Fatalf("event %q lacks the dry-run marker", rec.events[0].line)
	}
	assertKeys(t, s)
}

func TestManagerDialogNeverActsOnTheArchitectPane(t *testing.T) {
	e, rec, s := newMDExec(oneDecider(&countingDecider{choice: "Blue", answered: true}))
	e.Seats = seatMap{"manager.pane": "w1:p0", "architect.pane": mdPane}
	apply(t, e, mdT0, mdDialog(harmlessTail))
	apply(t, e, mdT0.Add(time.Hour), mdDialog(harmlessTail))
	apply(t, e, mdT0.Add(time.Hour), mdDialog("Run git push?\n1. Yes\n2. No"))
	assertEvents(t, rec)
	assertKeys(t, s)
}

func TestManagerDialogSendFailureIsRecorded(t *testing.T) {
	e, rec, s := newMDExec(oneDecider(&countingDecider{choice: "Blue", answered: true}))
	s.fail = true
	apply(t, e, mdT0, mdDialog(harmlessTail))
	if err := e.ApplyManagerDialog(context.Background(), mdT0.Add(3*time.Minute), mdDialog(harmlessTail)); err == nil {
		t.Fatal("ApplyManagerDialog = nil, want the send error")
	}
	assertEvents(t, rec, "manager dialog answered by fake: option 1 (", "manager dialog: answer failed")
	apply(t, e, mdT0.Add(4*time.Minute), mdDialog(harmlessTail))
	if len(rec.events) != 2 {
		t.Fatalf("events = %d, want no retry", len(rec.events))
	}
}

// TestLoopTickAppliesTheManagerDialog proves the loop hands the observer's
// dialog and its own clock to the executor.
func TestLoopTickAppliesTheManagerDialog(t *testing.T) {
	e, rec, s := newMDExec(oneDecider(&countingDecider{choice: "Blue", answered: true}))
	clock := &loopClock{now: mdT0}
	md := mdDialog(harmlessTail)
	l := &Loop{
		Observer: observerFunc(func(context.Context) (TickResult, error) {
			return TickResult{Input: watchdog.Input{Now: clock.now}, ManagerDialog: md}, nil
		}),
		Evaluate: func(watchdog.Input) []watchdog.Action { return nil },
		Executor: e,
		Clock:    clock,
	}
	for _, at := range []time.Duration{0, 90 * time.Second, 120 * time.Second} {
		clock.now = mdT0.Add(at)
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("Tick at %v: %v", at, err)
		}
	}
	assertEvents(t, rec, "manager dialog answered by fake: option 1 (")
	assertKeys(t, s, "1")
}

// TestManagerDialogForbiddenWordInLongTail: a dialog whose text was cut (the
// forbidden word fell off) is not readable whole and goes to the user (D-100).
func TestManagerDialogForbiddenWordInLongTail(t *testing.T) {
	long := "May I push these changes?\n" + strings.Repeat("a harmless detail line here\n", 30) + "1. Blue\n2. Green"
	md := mdDialog(long)
	md.TooLong = true
	if strings.Contains(md.Question.Text, "push") {
		t.Fatal("fixture: the question still holds the word, make the tail longer")
	}
	d := &countingDecider{choice: "Blue", answered: true}
	e, rec, s := newMDExec(oneDecider(d))
	apply(t, e, mdT0, md)
	apply(t, e, mdT0.Add(time.Hour), md)
	assertEvents(t, rec, "manager dialog: needs the user (dialog too long to read whole)")
	assertKeys(t, s)
	if d.calls != 0 {
		t.Fatalf("decider called %d times, want 0", d.calls)
	}
}

// TestManagerDialogReadErrorKeepsTheAnswerMemory: an unreadable tick between two
// sightings of an answered dialog never allows a second key.
func TestManagerDialogReadErrorKeepsTheAnswerMemory(t *testing.T) {
	e, rec, s := newMDExec(oneDecider(&countingDecider{choice: "Blue", answered: true}))
	apply(t, e, mdT0, mdDialog(harmlessTail))
	apply(t, e, mdT0.Add(120*time.Second), mdDialog(harmlessTail))
	apply(t, e, mdT0.Add(130*time.Second), &ManagerDialog{Pane: mdPane, ReadErr: "boom"})
	apply(t, e, mdT0.Add(140*time.Second), mdDialog(harmlessTail))
	apply(t, e, mdT0.Add(260*time.Second), mdDialog(harmlessTail))
	assertEvents(t, rec, "manager dialog answered by fake: option 1 (",
		"manager dialog: needs the user (pane tail unreadable)",
		"manager dialog: still present after the answer")
	assertKeys(t, s, "1")
}
