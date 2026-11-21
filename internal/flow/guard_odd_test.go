package flow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/report"
)

// oddRig drives checkStall one tick at a time on the API rig, with a settable
// odd mark. The rig's activity is readable and old and its API record is not an
// error, so the odd rule is the only thing that can act.
type oddRig struct {
	*apiRig
	mark    OddMark
	hasMark bool
	srcEr   error
	calls   int
}

// newOddRig builds the rig and wires the odd source: the fake returns the rig's
// current mark, ok and error, and counts its calls.
func newOddRig(t *testing.T) *oddRig {
	t.Helper()
	r := &oddRig{apiRig: newAPIRig(t)}
	r.e.deps.OddOutput = func(string, string) (OddMark, bool, error) {
		r.calls++
		return r.mark, r.hasMark, r.srcEr
	}
	return r
}

// set makes the next ticks read the newest mark as id and kind.
func (r *oddRig) set(id int64, kind string) {
	r.mark, r.hasMark, r.srcEr = OddMark{ID: id, Kind: kind}, true, nil
}

// clear makes the next ticks read no mark.
func (r *oddRig) clear() { r.mark, r.hasMark, r.srcEr = OddMark{}, false, nil }

// fail makes the next ticks read a source error.
func (r *oddRig) fail(err error) { r.srcEr = err }

func TestOddFirstMarkIsBaseline(t *testing.T) {
	r := newOddRig(t)
	r.set(5, "O1")
	r.ok(time.Second) // the baseline: the mark was already there when the wait began
	r.wantNotes()
	r.wantActions(0, 0)
	r.ok(time.Second) // the same mark again: nothing new
	r.wantNotes()
	r.wantActions(0, 0)

	r.set(6, "O1")
	r.ok(time.Second)
	r.wantNotes("watchdog: odd output (O1): interrupted the agent and asked it to continue")
	r.wantActions(1, 1)
	if !strings.Contains(r.e.herdr.prompts[0], "your last command ran for a long time") {
		t.Fatalf("prompt = %q, want the stall resume", r.e.herdr.prompts[0])
	}
	if len(r.e.herdr.interrupts) != 1 || r.e.herdr.interrupts[0] != "pane-1" {
		t.Fatalf("interrupts = %v, want the pane once", r.e.herdr.interrupts)
	}
	if !r.st.oddActed || r.st.stalls != 1 || !r.st.afterOutside {
		t.Fatalf("state = %+v, want one outside odd action", r.st)
	}
}

func TestOddNoMarkBaselineThenMarkActs(t *testing.T) {
	r := newOddRig(t)
	r.clear()
	r.ok(time.Second) // no mark: the baseline is 0
	r.wantActions(0, 0)

	r.set(1, "O3")
	r.ok(time.Second)
	r.wantNotes("watchdog: odd output (O3): interrupted the agent and asked it to continue")
	r.wantActions(1, 1)
}

func TestOddTwiceStopsOutside(t *testing.T) {
	r := newOddRig(t)
	r.set(1, "O1")
	r.ok(time.Second) // baseline
	r.ok(time.Second) // the same mark: nothing
	r.set(2, "O1")
	r.ok(time.Second) // first action
	r.set(3, "O2")
	_, _, err := r.tick(time.Second)
	var se stallError
	if !errors.As(err, &se) {
		t.Fatalf("error = %v, want a stallError", err)
	}
	if got, want := err.Error(), "stalled: odd output (O2) after the interrupt"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
	if !isOutside(err) {
		t.Fatalf("error = %v, want an outside cause", err)
	}
	if got := stopCause(err); got != causeOutside {
		t.Fatalf("stopCause = %q, want %q", got, causeOutside)
	}
	if got := runReasonOf("x", err); got != "stalled" {
		t.Fatalf("runReasonOf = %q, want stalled", got)
	}
	r.wantNotes(
		"watchdog: odd output (O1): interrupted the agent and asked it to continue",
		"watchdog: odd output twice: stopping",
	)
	r.wantActions(1, 1)
}

func TestOddAfterStallStopsOutside(t *testing.T) {
	r := newOddRig(t)
	r.clear()
	r.ok(time.Second) // baseline: no mark
	r.ok(11 * time.Minute)
	r.wantNotes("watchdog: stalled 10m0s: interrupted the agent and asked it to continue (rule)")
	r.wantActions(1, 1)

	r.set(1, "O3")
	_, _, err := r.tick(time.Second)
	var se stallError
	if !errors.As(err, &se) {
		t.Fatalf("error = %v, want a stallError", err)
	}
	if got, want := err.Error(), "stalled: odd output (O3) after the interrupt"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
	if !isOutside(err) {
		t.Fatalf("error = %v, want an outside cause", err)
	}
	r.wantNotes(
		"watchdog: stalled 10m0s: interrupted the agent and asked it to continue (rule)",
		"watchdog: odd output (O3) after the interrupt: stopping",
	)
	r.wantActions(1, 1)
}

func TestStallAfterOddStopsOutside(t *testing.T) {
	r := newOddRig(t)
	r.clear()
	r.ok(time.Second) // baseline: no mark
	r.set(1, "O1")
	r.ok(time.Second)
	r.wantActions(1, 1)

	_, _, err := r.tick(11 * time.Minute) // the stall clock restarted at the odd interrupt
	var se stallError
	if !errors.As(err, &se) {
		t.Fatalf("error = %v, want a stallError", err)
	}
	if got, want := err.Error(), "stalled: no activity for 10m0s after the interrupt"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
	if !isOutside(err) {
		t.Fatalf("error = %v, want an outside cause: the odd action came first", err)
	}
	r.wantNotes(
		"watchdog: odd output (O1): interrupted the agent and asked it to continue",
		"watchdog: stalled twice: stopping",
	)
	r.wantActions(1, 1)
}

func TestOddSourceErrorNoActionNoBaseline(t *testing.T) {
	r := newOddRig(t)
	r.fail(errors.New("ledger busy"))
	r.ok(time.Second) // unreadable: no action, and not the baseline
	r.wantNotes()
	r.wantActions(0, 0)
	if r.st.oddKnown {
		t.Fatal("oddKnown set by an unreadable answer; want the next readable one to be the baseline")
	}

	r.set(5, "O1")
	r.ok(time.Second) // the baseline
	r.wantActions(0, 0)
	r.set(6, "O1")
	r.ok(time.Second) // the action
	r.wantActions(1, 1)

	r.fail(errors.New("ledger busy"))
	r.ok(time.Second) // unreadable after the action: nothing
	r.wantNotes("watchdog: odd output (O1): interrupted the agent and asked it to continue")
	r.wantActions(1, 1)
}

func TestOddReportWins(t *testing.T) {
	r := newOddRig(t)
	r.clear()
	r.ok(time.Second) // baseline
	if err := report.Write(r.e.reportDir, "T-1", "", "done"); err != nil {
		t.Fatal(err)
	}
	r.set(1, "O1")
	text, got, err := r.tick(time.Second)
	if err != nil || !got || text != "done" {
		t.Fatalf("tick = %q, %v, %v; want the filed report", text, got, err)
	}
	r.wantNotes()
	r.wantActions(0, 0)
}

func TestOddOffWithoutSourceOrPane(t *testing.T) {
	r := newOddRig(t)
	r.set(1, "O1")
	r.e.deps.OddOutput = nil
	for i := 0; i < 3; i++ {
		r.ok(time.Second)
	}
	r.wantActions(0, 0)
	r.wantNotes()

	// With the source set but no pane, the guard never asks it.
	r2 := newOddRig(t)
	r2.set(1, "O1")
	r2.w.pane = ""
	for i := 0; i < 3; i++ {
		r2.ok(time.Second)
	}
	if r2.calls != 0 {
		t.Fatalf("odd source calls = %d, want 0 without a pane", r2.calls)
	}
	r2.wantActions(0, 0)
}

func TestOddActsWhenGuardOff(t *testing.T) {
	r := newOddRig(t)
	r.set(1, "O2")
	r.ok(time.Second) // baseline
	r.st.off = true   // D-617: the odd check runs before the guard-off check
	r.set(2, "O2")
	r.ok(time.Second)
	r.wantNotes("watchdog: odd output (O2): interrupted the agent and asked it to continue")
	r.wantActions(1, 1)
}

// A reviewer wait with no activity and no API error source is guarded by the odd
// source alone: one interrupt, and its resume is the read-only reviewer rule.
func TestOddReviewerWaitInterruptsOnce(t *testing.T) {
	e := newEnv(t)
	e.deps.StallAfter = 50 * time.Millisecond
	calls := 0
	e.deps.OddOutput = func(string, string) (OddMark, bool, error) {
		calls++
		if calls == 1 {
			return OddMark{}, false, nil // the baseline: no mark
		}
		return OddMark{ID: 1, Kind: "O1"}, true, nil
	}
	var notes []string
	note := func(kind, line string) error {
		notes = append(notes, kind+": "+line)
		return nil
	}
	e.herdr.onPrompt = func(string) {
		if err := report.Write(e.reportDir, "T-1", e.deps.reportRole(seatReviewer), "VERDICT: OK"); err != nil {
			t.Errorf("write report: %v", err)
		}
	}

	text, err := e.deps.waitReport(context.Background(), watched{id: "T-1", pane: "pane-1", harness: "fake", dir: e.repo, seat: seatReviewer, note: note})
	if err != nil {
		t.Fatalf("waitReport: %v", err)
	}
	if text != "VERDICT: OK" {
		t.Fatalf("report = %q, want the reviewer's", text)
	}
	if len(e.herdr.interrupts) != 1 || e.herdr.interrupts[0] != "pane-1" {
		t.Fatalf("interrupts = %v, want the pane once", e.herdr.interrupts)
	}
	if len(e.herdr.prompts) != 1 || !strings.Contains(e.herdr.prompts[0], "you are the read-only reviewer") {
		t.Fatalf("prompts = %q, want the read-only reviewer resume", e.herdr.prompts)
	}
	want := "watchdog: odd output (O1): interrupted the agent and asked it to continue"
	if len(notes) != 1 || notes[0] != want {
		t.Fatalf("notes = %q, want [%q]", notes, want)
	}
}
