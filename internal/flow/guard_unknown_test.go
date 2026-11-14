package flow

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

// unknownRig drives checkStall one tick at a time on a fake clock. Each tick
// advances the clock one millisecond; act answers the activity check of the
// tick. The stall bound is 20 ms, so the wait's mark is t0 and the rig starts
// with a fresh stallState.
type unknownRig struct {
	t     *testing.T
	e     env
	clk   *fakeClock
	act   func() (time.Time, error)
	notes []string
	w     watched
	st    stallState
	t0    time.Time
}

func newUnknownRig(t *testing.T) *unknownRig {
	t.Helper()
	e := newEnv(t)
	r := &unknownRig{t: t, e: e, clk: &fakeClock{now: time.Now()}}
	r.t0 = r.clk.now
	r.e.deps.Now = r.clk.Now
	r.e.deps.StallAfter = 20 * time.Millisecond
	r.w = watched{
		id: "T-1", pane: "pane-1", harness: "fake", dir: e.repo, seat: seatWriter,
		note: func(_, line string) error {
			r.notes = append(r.notes, line)
			return nil
		},
		activity: func(string, string) (time.Time, error) { return r.act() },
	}
	r.st = stallState{mark: r.clk.now}
	r.act = func() (time.Time, error) { return time.Time{}, errors.New("no session folder") }
	return r
}

// errs makes every activity check fail.
func (r *unknownRig) errs() {
	r.act = func() (time.Time, error) { return time.Time{}, errors.New("no session folder") }
}

// recent makes every activity check readable at the current clock time.
func (r *unknownRig) recent() {
	r.act = func() (time.Time, error) { return r.clk.now, nil }
}

// silent makes every activity check readable but old: the agent shows no
// activity since before the mark.
func (r *unknownRig) silent() {
	r.act = func() (time.Time, error) { return time.Time{}, nil }
}

// tick advances the clock one millisecond and runs one guard tick.
func (r *unknownRig) tick() (got bool, err error) {
	r.clk.now = r.clk.now.Add(time.Millisecond)
	_, got, err = r.e.deps.checkStall(context.Background(), r.w, &r.st)
	return got, err
}

// run runs n ticks and fails the test on any stall result or error.
func (r *unknownRig) run(n int) {
	r.t.Helper()
	for i := 0; i < n; i++ {
		got, err := r.tick()
		if err != nil || got {
			r.t.Fatalf("tick %d: got %v, err %v; want no report and no error", i, got, err)
		}
	}
}

func (r *unknownRig) wantNotes(want ...string) {
	r.t.Helper()
	if !reflect.DeepEqual(r.notes, want) {
		r.t.Fatalf("watchdog notes = %q, want %q", r.notes, want)
	}
}

func (r *unknownRig) wantNoAction() {
	r.t.Helper()
	if n := len(r.e.herdr.interrupts); n != 0 {
		r.t.Fatalf("interrupts = %v, want none", r.e.herdr.interrupts)
	}
	if n := len(r.e.herdr.prompts); n != 0 {
		r.t.Fatalf("prompts = %v, want none", r.e.herdr.prompts)
	}
}

// (a) An error on the first tick, then activity that is readable and recent:
// one note, no stall, and the guard stays on.
func TestUnknownActivityThenReadableRecentNoStall(t *testing.T) {
	r := newUnknownRig(t)
	r.errs()
	r.run(1)
	r.recent()
	r.run(3)
	r.wantNotes("activity unknown")
	r.wantNoAction()
	if r.st.off {
		t.Fatal("guard turned off; a readable tick after one error must keep it on")
	}
	if r.st.stalls != 0 {
		t.Fatalf("stalls = %d, want 0", r.st.stalls)
	}
}

// (b) An error on the first tick, then activity that is readable but older
// than the stall bound: the first stall interrupts and prompts, and the second
// stall of the same wait returns a stallError.
func TestUnknownActivityThenReadableOldStallsNormally(t *testing.T) {
	r := newUnknownRig(t)
	r.errs()
	r.run(1)
	r.silent()
	r.clk.now = r.clk.now.Add(30 * time.Millisecond) // past the stall bound since the mark
	got, err := r.tick()
	if err != nil || got {
		t.Fatalf("first stall: got %v, err %v; want the interrupt and no error", got, err)
	}
	if !reflect.DeepEqual(r.e.herdr.interrupts, []string{"pane-1"}) {
		t.Fatalf("interrupts = %v, want the pane once", r.e.herdr.interrupts)
	}
	if len(r.e.herdr.prompts) != 1 {
		t.Fatalf("prompts = %d, want the stall prompt", len(r.e.herdr.prompts))
	}
	r.clk.now = r.clk.now.Add(30 * time.Millisecond)
	_, err = r.tick()
	var se stallError
	if !errors.As(err, &se) {
		t.Fatalf("second stall error = %v, want a stallError", err)
	}
	if len(r.e.herdr.interrupts) != 1 {
		t.Fatalf("interrupts = %v, want no second interrupt", r.e.herdr.interrupts)
	}
	r.wantNotes("activity unknown", "stalled 20ms: interrupted the agent and asked it to continue (rule)", "stalled twice: stopping")
}

// (c) Activity unreadable for longer than the stall bound: one "activity
// unknown" note, then one "guard off" note, no interrupt, no stallError, and
// the later ticks do nothing.
func TestUnknownActivityLongerThanStallAfterTurnsGuardOff(t *testing.T) {
	r := newUnknownRig(t)
	r.errs()
	for i := 0; i < 60; i++ { // 60 ms of unreadable activity against a 20 ms bound
		got, err := r.tick()
		if err != nil || got {
			t.Fatalf("tick %d: got %v, err %v; want no report and no error", i, got, err)
		}
	}
	if !r.st.off {
		t.Fatal("guard still on after activity was unreadable for longer than stallAfter")
	}
	r.wantNotes("activity unknown", "activity unknown: guard off")
	r.wantNoAction()
	r.run(10)
	r.wantNotes("activity unknown", "activity unknown: guard off")
	r.wantNoAction()
}

// (d) Several unreadable ticks inside the stall bound write one note line.
func TestUnknownActivityWritesOneNoteAcrossTicks(t *testing.T) {
	r := newUnknownRig(t)
	r.errs()
	for i := 0; i < 10; i++ { // 10 ms, inside the 20 ms bound
		if _, err := r.tick(); err != nil {
			t.Fatalf("tick %d: %v", i, err)
		}
	}
	r.wantNotes("activity unknown")
	if r.st.off {
		t.Fatal("guard turned off inside stallAfter")
	}
}

// (e) An unreadable stretch cleared by a readable tick, then a new unreadable
// stretch: the new stretch starts its own clock (it does not inherit the old
// one) and writes no new "activity unknown" note, since the note is once per
// wait.
func TestUnknownActivityNewStretchStartsItsOwnClock(t *testing.T) {
	r := newUnknownRig(t)
	r.errs()
	if _, err := r.tick(); err != nil { // stretch 1 starts at t0+1ms
		t.Fatal(err)
	}
	if _, err := r.tick(); err != nil { // t0+2ms
		t.Fatal(err)
	}
	r.recent()
	r.run(1) // t0+3ms: readable, clears stretch 1
	r.errs()
	r.run(20) // stretch 2 starts at t0+4ms; now t0+23ms
	if r.st.off {
		t.Fatal("guard turned off 19 ms into the second stretch; the stretch clock was not restarted")
	}
	r.wantNotes("activity unknown")
	r.run(3) // t0+26ms: 22 ms into the second stretch, past the 20 ms bound
	if !r.st.off {
		t.Fatal("guard still on after the second stretch outlasted stallAfter")
	}
	r.wantNotes("activity unknown", "activity unknown: guard off")
	r.wantNoAction()
}

// (f) The wait's mark is older than the stall bound and activity fails on that
// tick: no interrupt, no prompt, no stallError, only the one note.
func TestUnknownActivityNeverStallsOnAnUnreadableTick(t *testing.T) {
	r := newUnknownRig(t)
	r.clk.now = r.clk.now.Add(30 * time.Millisecond) // the mark is now older than stallAfter
	r.errs()
	got, err := r.tick()
	if err != nil || got {
		t.Fatalf("tick with unreadable activity: got %v, err %v; want no report and no error", got, err)
	}
	r.wantNoAction()
	r.wantNotes("activity unknown")
	if r.st.off {
		t.Fatal("guard turned off on the first unreadable tick")
	}
	if r.st.stalls != 0 {
		t.Fatalf("stalls = %d, want 0 on an unreadable tick", r.st.stalls)
	}
}
