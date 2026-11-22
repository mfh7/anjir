package flow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/report"
)

// countingHerdr counts the pane reads of the idle rule.
type countingHerdr struct {
	*fakeHerdr
	reads int
}

func (c *countingHerdr) PaneState(ctx context.Context, pane string) (herdr.PaneState, error) {
	c.reads++
	return c.fakeHerdr.PaneState(ctx, pane)
}

// idleRig drives checkStall one tick at a time for a reviewer wait that has no
// activity source and the pane idle rule on. The stall bound is 10 minutes, so
// the idle sample is 30 seconds.
type idleRig struct {
	t     *testing.T
	e     env
	clk   *fakeClock
	herdr *countingHerdr
	notes []string
	w     watched
	st    stallState
}

func newIdleRig(t *testing.T) *idleRig {
	t.Helper()
	e := newEnv(t)
	r := &idleRig{t: t, clk: &fakeClock{now: time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)}}
	e.deps.Now = r.clk.Now
	e.deps.StallAfter = 10 * time.Minute
	r.herdr = &countingHerdr{fakeHerdr: e.herdr}
	e.deps.Herdr = r.herdr
	r.e = e
	r.w = watched{
		id: "T-1", pane: "pane-1", harness: "other", dir: e.repo, seat: seatReviewer,
		note: func(kind, line string) error {
			r.notes = append(r.notes, kind+": "+line)
			return nil
		},
		paneIdle: true,
	}
	r.st = stallState{mark: r.clk.now}
	return r
}

// start runs the first tick just after the wait began: the pane reads idle and
// the idle stretch starts at the wait's own mark.
func (r *idleRig) start() {
	r.t.Helper()
	r.ok(time.Millisecond)
}

// tick advances the clock by d and runs one guard tick.
func (r *idleRig) tick(d time.Duration) (string, bool, error) {
	r.clk.now = r.clk.now.Add(d)
	return r.e.deps.checkStall(context.Background(), r.w, &r.st)
}

// ok ticks and fails unless the tick takes no action.
func (r *idleRig) ok(d time.Duration) {
	r.t.Helper()
	if text, got, err := r.tick(d); err != nil || got {
		r.t.Fatalf("tick: %q, %v, %v; want no report and no error", text, got, err)
	}
}

func (r *idleRig) wantNotes(want ...string) {
	r.t.Helper()
	if strings.Join(r.notes, "\n") != strings.Join(want, "\n") {
		r.t.Fatalf("notes = %q, want %q", r.notes, want)
	}
}

func (r *idleRig) wantActions(interrupts, prompts int) {
	r.t.Helper()
	if len(r.e.herdr.interrupts) != interrupts || len(r.e.herdr.prompts) != prompts {
		r.t.Fatalf("interrupts = %d, prompts = %d; want %d and %d", len(r.e.herdr.interrupts), len(r.e.herdr.prompts), interrupts, prompts)
	}
}

// idleTenMinutes ticks twenty idle samples: ten minutes, not past the bound.
func (r *idleRig) idleTenMinutes() {
	r.t.Helper()
	for i := 0; i < 20; i++ {
		r.ok(30 * time.Second)
	}
}

func TestIdleReviewerFirstInterrupts(t *testing.T) {
	r := newIdleRig(t)
	r.start()
	r.idleTenMinutes()
	r.wantActions(0, 0)
	r.wantNotes()
	r.ok(30 * time.Second) // past the bound: the one interrupt

	r.wantActions(1, 1)
	if got := r.e.herdr.interrupts; len(got) != 1 || got[0] != "pane-1" {
		t.Fatalf("interrupts = %v, want the reviewer pane once", got)
	}
	if got := r.e.herdr.prompts; len(got) != 1 || !strings.Contains(got[0], "read-only reviewer") || !strings.Contains(got[0], "the review") {
		t.Fatalf("prompt = %q, want the read-only resume rule", got)
	}
	r.wantNotes("watchdog: stalled 10m0s: interrupted the agent and asked it to continue (rule)")
}

func TestIdleReviewerSecondEndsWait(t *testing.T) {
	r := newIdleRig(t)
	r.start()
	r.idleTenMinutes()
	r.ok(30 * time.Second) // the first action: the interrupt
	r.wantActions(1, 1)

	r.idleTenMinutes()
	_, _, err := r.tick(30 * time.Second)
	var se stallError
	if !errors.As(err, &se) {
		t.Fatalf("second idle error = %v, want a stallError", err)
	}
	if !se.idle {
		t.Fatalf("stallError = %+v, want the idle rule named", se)
	}
	if !isOutside(err) {
		t.Fatalf("error = %v, want an outside cause", err)
	}
	if got, want := err.Error(), "stalled: reviewer idle for 10m0s after the interrupt"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
	r.wantActions(1, 1) // no second interrupt
	r.wantNotes(
		"watchdog: stalled 10m0s: interrupted the agent and asked it to continue (rule)",
		"watchdog: reviewer idle twice: ending the round",
	)
}

func TestIdleDoneStatusCounts(t *testing.T) {
	r := newIdleRig(t)
	r.herdr.status = "done" // herdr says done for a finished turn in an unfocused pane
	r.start()
	r.idleTenMinutes()
	r.wantActions(0, 0)
	r.ok(30 * time.Second)
	r.wantActions(1, 1)
}

func TestIdleWorkingPaneNeverActs(t *testing.T) {
	r := newIdleRig(t)
	r.herdr.status = "working"
	r.start()
	for i := 0; i < 60; i++ { // thirty minutes of a slow but working round
		r.ok(30 * time.Second)
	}
	r.wantActions(0, 0)
	r.wantNotes()
}

// A pane that goes back to work between two samples is never cut: only the tick
// that read the pane acts, never an older idle sample.
func TestIdleWorkingBetweenSamplesNotCut(t *testing.T) {
	r := newIdleRig(t)
	r.start()
	r.idleTenMinutes()
	r.wantActions(0, 0)
	r.herdr.status = "working"
	r.ok(time.Second) // past the bound, but no sample has looked at the pane since
	r.wantActions(0, 0)
	r.ok(30 * time.Second) // the next sample sees the working pane and ends the stretch
	for i := 0; i < 20; i++ {
		r.ok(30 * time.Second)
	}
	r.wantActions(0, 0)
	r.wantNotes()
}

// An invalid sample past the bound takes no action and keeps the stretch: only a
// sample that read the pane may act, and the next idle sample still acts.
func TestIdleInvalidSampleThenNoAction(t *testing.T) {
	cases := []struct {
		name  string
		set   func(h *fakeHerdr)
		clear func(h *fakeHerdr)
	}{
		{"pane error", func(h *fakeHerdr) { h.paneErr = errors.New("herdr: pane get failed") }, func(h *fakeHerdr) { h.paneErr = nil }},
		{"pane gone", func(h *fakeHerdr) { h.paneGone = true }, func(h *fakeHerdr) { h.paneGone = false }},
		{"no agent", func(h *fakeHerdr) { h.noAgent = true }, func(h *fakeHerdr) { h.noAgent = false }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newIdleRig(t)
			r.start()
			r.idleTenMinutes() // the last sample read the pane idle
			r.wantActions(0, 0)
			c.set(r.e.herdr)
			r.ok(30 * time.Second) // the sample reads an invalid pane: no action, stretch kept
			r.ok(time.Second)      // between samples: no action either, past the bound
			r.wantActions(0, 0)
			r.wantNotes()
			c.clear(r.e.herdr)
			r.ok(30 * time.Second) // the next sample reads idle: the kept stretch acts
			r.wantActions(1, 1)
		})
	}
}

func TestIdleStretchRestartsOnWork(t *testing.T) {
	r := newIdleRig(t)
	r.start()
	for i := 0; i < 18; i++ { // nine minutes idle
		r.ok(30 * time.Second)
	}
	r.herdr.status = "working"
	r.ok(30 * time.Second) // one working sample: the idle stretch ends
	r.herdr.status = ""
	for i := 0; i < 18; i++ { // nine minutes idle again
		r.ok(30 * time.Second)
	}
	r.wantActions(0, 0)
	for i := 0; i < 4; i++ { // two more minutes idle: the new stretch passes the bound
		r.ok(30 * time.Second)
	}
	r.wantActions(1, 1)
}

func TestIdlePaneReadErrorNoAction(t *testing.T) {
	cases := []struct {
		name string
		set  func(h *fakeHerdr)
	}{
		{"pane error", func(h *fakeHerdr) { h.paneErr = errors.New("herdr: pane get failed") }},
		{"pane gone", func(h *fakeHerdr) { h.paneGone = true }},
		{"no agent", func(h *fakeHerdr) { h.noAgent = true }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newIdleRig(t)
			c.set(r.e.herdr)
			r.start()
			for i := 0; i < 40; i++ { // twenty minutes: twice the bound
				r.ok(30 * time.Second)
			}
			r.wantActions(0, 0)
			r.wantNotes()
		})
	}
}

func TestIdleReportWins(t *testing.T) {
	t.Run("before the first action", func(t *testing.T) {
		r := newIdleRig(t)
		r.start()
		r.idleTenMinutes()
		if err := report.Write(r.e.reportDir, "T-1", r.e.deps.reportRole(seatReviewer), "VERDICT: OK"); err != nil {
			t.Fatalf("write report: %v", err)
		}
		text, got, err := r.tick(30 * time.Second)
		if err != nil || !got {
			t.Fatalf("tick = %q, %v, %v; want the report", text, got, err)
		}
		if text != "VERDICT: OK" {
			t.Fatalf("text = %q, want the report", text)
		}
		r.wantActions(0, 0)
		r.wantNotes()
	})

	t.Run("before the second action", func(t *testing.T) {
		r := newIdleRig(t)
		r.start()
		r.idleTenMinutes()
		r.ok(30 * time.Second) // the first action
		r.idleTenMinutes()
		if err := report.Write(r.e.reportDir, "T-1", r.e.deps.reportRole(seatReviewer), "VERDICT: OK"); err != nil {
			t.Fatalf("write report: %v", err)
		}
		text, got, err := r.tick(30 * time.Second)
		if err != nil || !got {
			t.Fatalf("tick = %q, %v, %v; want the report", text, got, err)
		}
		if text != "VERDICT: OK" {
			t.Fatalf("text = %q, want the report", text)
		}
		r.wantActions(1, 1)
		r.wantNotes("watchdog: stalled 10m0s: interrupted the agent and asked it to continue (rule)")
	})
}

func TestIdleAfterOddSecondIsIdle(t *testing.T) {
	r := newIdleRig(t)
	calls := 0
	r.e.deps.OddOutput = func(string, string) (OddMark, bool, error) {
		calls++
		if calls == 1 {
			return OddMark{}, false, nil // the baseline: no mark
		}
		return OddMark{ID: 1, Kind: "O1"}, true, nil
	}
	r.start()
	r.ok(30 * time.Second) // the odd mark: the wait's first action is the odd one
	r.wantActions(1, 1)
	r.idleTenMinutes()
	_, _, err := r.tick(30 * time.Second)
	var se stallError
	if !errors.As(err, &se) {
		t.Fatalf("idle after the odd action = %v, want a stallError", err)
	}
	if !se.idle || se.odd != "" {
		t.Fatalf("stallError = %+v, want the idle rule, not the odd one", se)
	}
	if !isOutside(err) {
		t.Fatalf("error = %v, want an outside cause", err)
	}
	r.wantNotes(
		"watchdog: odd output (O1): interrupted the agent and asked it to continue",
		"watchdog: reviewer idle twice: ending the round",
	)
}

func TestIdleOffWithoutPaneIdle(t *testing.T) {
	r := newIdleRig(t)
	r.w.paneIdle = false // a reviewer wait as before: no pane rule
	r.start()
	for i := 0; i < 60; i++ {
		r.ok(30 * time.Second)
	}
	r.wantActions(0, 0)
	r.wantNotes()
	if r.herdr.reads != 0 {
		t.Fatalf("pane reads = %d, want none with the rule off", r.herdr.reads)
	}
}

func TestIdleSampleBound(t *testing.T) {
	r := newIdleRig(t)
	r.start()
	for i := 0; i < 599; i++ {
		r.ok(time.Second)
	}
	// Ten minutes of one second ticks at one read per thirty second sample:
	// the first tick's read and then one every thirty seconds.
	if got, want := r.herdr.reads, 20; got != want {
		t.Fatalf("pane reads = %d, want %d", got, want)
	}
}
