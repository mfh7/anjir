package flow

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/report"
)

// apiRig drives checkStall one tick at a time on a fake clock with a settable
// API error record and pane status. The stall bound is 10 minutes, the backoff
// one minute; activity is readable but old, so the stall rule fires once the
// clock passes the bound.
type apiRig struct {
	t     *testing.T
	e     env
	clk   *fakeClock
	rec   APIRecord
	isErr bool
	srcEr error
	notes []string // "kind: line"
	w     watched
	st    stallState
}

func newAPIRig(t *testing.T) *apiRig {
	t.Helper()
	r := &apiRig{t: t, e: newEnv(t), clk: &fakeClock{now: time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)}}
	r.e.deps.Now = r.clk.Now
	r.e.deps.StallAfter = 10 * time.Minute
	r.w = watched{
		id: "T-1", pane: "pane-1", harness: "claude", dir: r.e.repo, seat: seatWriter,
		note: func(kind, line string) error {
			r.notes = append(r.notes, kind+": "+line)
			return nil
		},
		activity: func(string, string) (time.Time, error) { return time.Time{}, nil },
		apiError: func(string, string) (APIRecord, bool, error) { return r.rec, r.isErr, r.srcEr },
	}
	r.st = stallState{mark: r.clk.now}
	return r
}

// fail sets the newest message record to an API error.
func (r *apiRig) fail(id string, status int, code string, transient *bool) {
	r.rec, r.isErr = APIRecord{ID: id, Status: status, Code: code, Transient: transient}, true
}

// recover makes the newest message record a normal one.
func (r *apiRig) recover() { r.isErr = false }

// tick advances the clock by d and runs one guard tick.
func (r *apiRig) tick(d time.Duration) (string, bool, error) {
	r.clk.now = r.clk.now.Add(d)
	return r.e.deps.checkStall(context.Background(), r.w, &r.st)
}

func (r *apiRig) ok(d time.Duration) {
	r.t.Helper()
	if text, got, err := r.tick(d); err != nil || got {
		r.t.Fatalf("tick: %q, %v, %v; want no report and no error", text, got, err)
	}
}

func (r *apiRig) wantNotes(want ...string) {
	r.t.Helper()
	if !reflect.DeepEqual(r.notes, want) && !(len(want) == 0 && len(r.notes) == 0) {
		r.t.Fatalf("notes = %q, want %q", r.notes, want)
	}
}

func (r *apiRig) wantActions(interrupts, prompts int) {
	r.t.Helper()
	if len(r.e.herdr.interrupts) != interrupts || len(r.e.herdr.prompts) != prompts {
		r.t.Fatalf("interrupts = %d, prompts = %d; want %d and %d", len(r.e.herdr.interrupts), len(r.e.herdr.prompts), interrupts, prompts)
	}
}

func TestAPITransientOneEventThenPromptAfterBackoff(t *testing.T) {
	r := newAPIRig(t)
	r.fail("e1", 503, "", nil)
	for i := 0; i < 5; i++ {
		r.ok(10 * time.Second) // 50 s: before the backoff
	}
	r.wantNotes("watchdog: api error: 503")
	r.wantActions(0, 0)
	r.ok(25 * time.Second) // 75 s: past the backoff
	r.wantActions(1, 1)
	if r.st.stalls != 1 {
		t.Fatalf("stalls = %d, want 1: the prompt counts as the first stall", r.st.stalls)
	}
	if !r.st.mark.Equal(r.clk.now) {
		t.Fatalf("mark = %v, want now %v", r.st.mark, r.clk.now)
	}
	if !strings.HasPrefix(r.notes[1], "watchdog: stalled ") {
		t.Fatalf("notes = %q, want the stall note after the event", r.notes)
	}
	for i := 0; i < 5; i++ {
		r.ok(time.Second) // still the same error: no second prompt, no second event
	}
	r.wantActions(1, 1)
	if len(r.notes) != 2 {
		t.Fatalf("notes = %q", r.notes)
	}
}

func TestAPITransientSecondEpisodeOrStallStopsTheTask(t *testing.T) {
	r := newAPIRig(t)
	r.fail("e1", 503, "", nil)
	r.ok(time.Second)
	r.ok(2 * time.Minute)
	r.wantActions(1, 1)
	// A second episode in the same wait.
	r.recover()
	r.ok(time.Second)
	r.fail("e2", 529, "", nil)
	r.ok(time.Second)
	_, _, err := r.tick(2 * time.Minute)
	var se stallError
	if !errors.As(err, &se) {
		t.Fatalf("err = %v, want a stallError", err)
	}
	if got := r.notes[len(r.notes)-1]; got != "watchdog: stalled twice: stopping" {
		t.Fatalf("last note = %q", got)
	}
	r.wantActions(1, 1)

	// A stall after the api prompt ends the wait the same way.
	r = newAPIRig(t)
	r.fail("e1", 503, "", nil)
	r.ok(time.Second)
	r.ok(2 * time.Minute)
	r.recover()
	_, _, err = r.tick(11 * time.Minute)
	if !errors.As(err, &se) {
		t.Fatalf("stall after the api prompt: err = %v, want a stallError", err)
	}
}

func TestAPITransientAgentWorkingNoEventNoAction(t *testing.T) {
	r := newAPIRig(t)
	r.e.herdr.status = "working"
	r.fail("e1", 503, "", nil)
	for i := 0; i < 5; i++ {
		r.ok(time.Minute)
	}
	r.wantNotes()
	r.wantActions(0, 0)
}

func TestAPITransientReplacedBeforeBackoffNoPrompt(t *testing.T) {
	r := newAPIRig(t)
	r.fail("e1", 503, "", nil)
	r.ok(time.Second)
	r.recover()
	r.ok(2 * time.Minute)
	r.wantActions(0, 0)
	r.wantNotes("watchdog: api error: 503")
	if r.st.stalls != 0 {
		t.Fatalf("stalls = %d", r.st.stalls)
	}
}

func TestAPINonTransientBlocksWithoutPrompt(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int
		code   string
		tr     *bool
		label  string
	}{
		{"transient false", 500, "", bptr(false), "500"},
		{"usage limit", 429, "usage_limit_reached", nil, "usage_limit_reached"},
		{"credits", 400, "model_requires_usage_credits", nil, "model_requires_usage_credits"},
		{"401", 401, "", nil, "401"},
		{"403", 403, "", nil, "403"},
		{"429 unknown", 429, "", nil, "429"},
		{"no status", 0, "", nil, "unknown"},
	} {
		r := newAPIRig(t)
		r.fail("e1", c.status, c.code, c.tr)
		for i := 0; i < 5; i++ {
			r.ok(time.Minute)
		}
		// Hours of silence, many times the stall bound: the stall clock is paused.
		r.ok(2 * time.Hour)
		r.ok(2 * time.Hour)
		r.wantNotes("api-block: api error: " + c.label)
		r.wantActions(0, 0)
		if r.st.stalls != 0 || r.st.off {
			t.Fatalf("%s: stalls = %d, off = %v", c.name, r.st.stalls, r.st.off)
		}
	}
}

func TestAPINonTransientClearsWhenRecordReplaced(t *testing.T) {
	r := newAPIRig(t)
	r.fail("e1", 429, "usage_limit_reached", nil)
	r.ok(time.Minute)
	r.ok(3 * time.Hour)
	r.recover()
	r.ok(time.Minute)
	r.wantNotes("api-block: api error: usage_limit_reached", "api-clear: api error cleared")
	if !r.st.mark.Equal(r.clk.now) {
		t.Fatalf("mark = %v, want now %v", r.st.mark, r.clk.now)
	}
	// Silence counts from the clear, not from the old mark: no stall yet.
	r.ok(9 * time.Minute)
	r.wantActions(0, 0)
	if len(r.notes) != 2 {
		t.Fatalf("notes = %q", r.notes)
	}
	// A later real stall is counted from that moment.
	r.ok(2 * time.Minute)
	r.wantActions(1, 1)
	if r.st.stalls != 1 {
		t.Fatalf("stalls = %d", r.st.stalls)
	}
	// A new error record is a new episode with a new api-block.
	r.fail("e2", 429, "usage_limit_reached", nil)
	r.ok(time.Second)
	if got := r.notes[len(r.notes)-1]; got != "api-block: api error: usage_limit_reached" {
		t.Fatalf("notes = %q", r.notes)
	}
	r.ok(time.Second)
	n := 0
	for _, l := range r.notes {
		if strings.HasPrefix(l, "api-block") {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("api-block events = %d, want 2", n)
	}
}

func TestAPINonTransientClearsWhenAgentWorksAgain(t *testing.T) {
	r := newAPIRig(t)
	r.fail("e1", 403, "", nil)
	r.ok(time.Minute)
	r.e.herdr.status = "working"
	r.ok(time.Minute)
	r.ok(time.Minute)
	r.wantNotes("api-block: api error: 403", "api-clear: api error cleared")
	if !r.st.mark.Equal(r.clk.now.Add(-time.Minute)) {
		t.Fatalf("mark = %v, want the tick of the clear", r.st.mark)
	}
}

func TestAPINonTransientNewRecordWhileBlocked(t *testing.T) {
	r := newAPIRig(t)
	r.fail("e1", 403, "", nil)
	r.ok(time.Minute)
	r.fail("e2", 401, "", nil)
	r.ok(time.Minute)
	r.wantNotes("api-block: api error: 403", "api-clear: api error cleared", "api-block: api error: 401")
}

func TestAPIWorkerTimeoutStillEndsTheWait(t *testing.T) {
	e := newEnv(t)
	e.deps.WorkerTimeout = 80 * time.Millisecond
	e.deps.StallAfter = 50 * time.Millisecond
	e.deps.Activity = func(string, string) (time.Time, error) { return time.Time{}, nil }
	e.deps.APIError = func(string, string) (APIRecord, bool, error) {
		return APIRecord{ID: "e1", Status: 429, Code: "usage_limit_reached"}, true, nil
	}
	e.deps.Harnesses["claude"] = e.deps.Harnesses["fake"]
	_, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "claude"})
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Run: %v, want the worker timeout", err)
	}
	if len(e.herdr.interrupts) != 0 || len(e.herdr.prompts) > 1 {
		t.Fatalf("interrupts = %v, prompts = %d: a blocked wait gets no stall action", e.herdr.interrupts, len(e.herdr.prompts))
	}
}

func TestAPIFiledReportWinsOverActions(t *testing.T) {
	for _, tr := range []bool{true, false} {
		r := newAPIRig(t)
		if tr {
			r.fail("e1", 503, "", nil)
		} else {
			r.fail("e1", 403, "", nil)
		}
		if err := report.Write(r.e.reportDir, "T-1", "", "done"); err != nil {
			t.Fatal(err)
		}
		text, got, err := r.tick(2 * time.Minute)
		if err != nil || !got || text != "done" {
			t.Fatalf("transient=%v: %q, %v, %v; want the report", tr, text, got, err)
		}
		r.wantNotes()
		r.wantActions(0, 0)
	}
}

func TestAPISourceOrPaneErrorDoNothing(t *testing.T) {
	r := newAPIRig(t)
	r.fail("e1", 503, "", nil)
	r.srcEr = errors.New("unreadable")
	r.ok(5 * time.Minute)
	r.srcEr = nil
	r.e.herdr.paneErr = errors.New("herdr down")
	r.ok(5 * time.Minute)
	r.wantNotes()
	r.wantActions(0, 0)
	// A blocked episode stays blocked through a source error.
	r = newAPIRig(t)
	r.fail("e1", 403, "", nil)
	r.ok(time.Minute)
	r.srcEr = errors.New("unreadable")
	r.ok(3 * time.Hour)
	r.wantNotes("api-block: api error: 403")
	r.wantActions(0, 0)
}

func TestAPIOffForOtherHarnessAndNilSource(t *testing.T) {
	r := newAPIRig(t)
	r.w.harness = "pi"
	r.fail("e1", 503, "", nil)
	r.ok(time.Minute)
	r.wantNotes()
	// A plain silence still stalls as before.
	r.ok(11 * time.Minute)
	r.wantActions(1, 1)

	r = newAPIRig(t)
	r.w.apiError = nil
	r.ok(time.Minute)
	r.ok(11 * time.Minute)
	r.wantActions(1, 1)
}

// With no API episode active, a source or pane error holds nothing: the stall
// rule runs on that tick, so a long silence still gets its stall action.
func TestAPIReadErrorsWithoutEpisodeLetStallRuleRun(t *testing.T) {
	r := newAPIRig(t)
	r.fail("e1", 503, "", nil)
	r.srcEr = errors.New("unreadable")
	r.ok(9 * time.Minute)
	r.wantActions(0, 0)
	r.ok(2 * time.Minute)
	r.wantActions(1, 1)

	r = newAPIRig(t)
	r.fail("e1", 503, "", nil)
	r.e.herdr.paneErr = errors.New("herdr down")
	r.ok(9 * time.Minute)
	r.wantActions(0, 0)
	r.ok(2 * time.Minute)
	r.wantActions(1, 1)
}

// A source that errors on every tick never hides a real stall: the stall
// prompt comes after the stall bound, at the same tick as without the API
// guard.
func TestAPISourceAlwaysErrorsStillStalls(t *testing.T) {
	run := func(alwaysErr bool) (firstStall time.Duration) {
		r := newAPIRig(t)
		if alwaysErr {
			r.srcEr = errors.New("unreadable")
		} else {
			r.w.apiError = nil
		}
		start := r.clk.now
		for i := 0; i < 30 && len(r.e.herdr.prompts) == 0; i++ {
			r.ok(time.Minute)
		}
		if len(r.e.herdr.prompts) != 1 || len(r.e.herdr.interrupts) != 1 {
			t.Fatalf("alwaysErr=%v: prompts = %d, interrupts = %d; want one stall action", alwaysErr, len(r.e.herdr.prompts), len(r.e.herdr.interrupts))
		}
		return r.clk.now.Sub(start)
	}
	with, without := run(true), run(false)
	if with != without || with <= 10*time.Minute {
		t.Fatalf("first stall after %v with a failing source, %v without: want the same, after the 10 minute bound", with, without)
	}
}

// A block episode that is active holds the stall rule through a source error
// and a pane error, until the episode ends.
func TestAPIBlockedEpisodeHoldsThroughReadErrors(t *testing.T) {
	r := newAPIRig(t)
	r.fail("e1", 403, "", nil)
	r.ok(time.Minute)
	r.srcEr = errors.New("unreadable")
	r.ok(3 * time.Hour)
	r.srcEr = nil
	r.e.herdr.paneErr = errors.New("herdr down")
	r.ok(3 * time.Hour)
	r.wantNotes("api-block: api error: 403")
	r.wantActions(0, 0)
	if !r.st.apiBlocked || r.st.stalls != 0 {
		t.Fatalf("apiBlocked = %v, stalls = %d: the episode must still hold", r.st.apiBlocked, r.st.stalls)
	}
	// The episode ends when the record is replaced: the stall clock restarts
	// from that tick, and the silence after it stalls as usual.
	r.e.herdr.paneErr = nil
	r.recover()
	r.ok(time.Minute)
	r.wantNotes("api-block: api error: 403", "api-clear: api error cleared")
	r.ok(9 * time.Minute)
	r.wantActions(0, 0)
	r.ok(2 * time.Minute)
	r.wantActions(1, 1)
}

// A transient error first seen after the stall bound still waits its full
// backoff: the prompt comes from the api rule, one minute after the first tick.
func TestAPITransientWaitsFullBackoffEvenPastStallBound(t *testing.T) {
	r := newAPIRig(t)
	r.fail("e1", 503, "", nil)
	r.ok(11 * time.Minute)
	r.wantActions(0, 0)
	r.ok(30 * time.Second)
	r.wantActions(0, 0)
	r.ok(40 * time.Second)
	r.wantActions(1, 1)
	if r.st.stalls != 1 {
		t.Fatalf("stalls = %d, want 1", r.st.stalls)
	}
}
