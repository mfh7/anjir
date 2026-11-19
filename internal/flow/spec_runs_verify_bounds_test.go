package flow

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/flow/internal/plan"
	"github.com/mfh7/anjir/v2/internal/report"
)

// f4bHeadErrGit answers Head with a fixed error and counts the calls, so a
// test can fail Head at the one place that reads it.
type f4bHeadErrGit struct {
	*fakeGit
	err   error
	calls int
}

func (g *f4bHeadErrGit) Head(_, _ string) (string, error) {
	g.calls++
	return "", g.err
}

// TestF4NextReviewLaneNoCaps pins the cap check of nextReviewLane: with no cap
// map the pick reads no changed lines, and with one it reads them once.
func TestF4NextReviewLaneNoCaps(t *testing.T) {
	e := newEnv(t)
	s := reviewStep{req: Request{ReviewerAlts: []Lane{laneB}}}
	lane, ok := e.deps.nextReviewLane(s, nil)
	if !ok || lane != laneB {
		t.Fatalf("nextReviewLane without caps = (%+v, %v), want the one untried alternative", lane, ok)
	}
	if e.git.changedLinesCalls != 0 {
		t.Fatalf("ChangedLines calls without caps = %d, want 0", e.git.changedLinesCalls)
	}
	s.caps = map[string]int{"m-a": 100}
	lane, ok = e.deps.nextReviewLane(s, nil)
	if !ok || lane != laneB {
		t.Fatalf("nextReviewLane with caps = (%+v, %v), want the one untried alternative", lane, ok)
	}
	if e.git.changedLinesCalls != 1 {
		t.Fatalf("ChangedLines calls with caps = %d, want 1", e.git.changedLinesCalls)
	}
}

// TestF4AdoptZeroID pins the id guard of adopt: id 0 is not a run, so it is
// never opened and endAll has nothing to end; a real id is opened and its end
// failure is named.
func TestF4AdoptZeroID(t *testing.T) {
	isolate(t)
	runs := newRunBook(closedLedger(t))
	runs.adopt(0)
	if err := runs.endAll("stopped", "boom"); err != nil {
		t.Fatalf("endAll after adopt(0) = %v, want nil", err)
	}
	runs.adopt(7)
	err := runs.endAll("stopped", "boom")
	if err == nil || !strings.Contains(err.Error(), "end run 7") {
		t.Fatalf("endAll after adopt(7) = %v, want an error naming end run 7", err)
	}
}

// TestF4ChildTestCmdLimit pins the rune limit of ticketTestCmd: 300 runes pass
// whole, 301 are refused with the exact count.
func TestF4ChildTestCmdLimit(t *testing.T) {
	cmd := strings.Repeat("é", 300)
	got, err := ticketTestCmd(plan.Ticket{ID: "a", TestCmd: cmd})
	if err != nil || got != cmd {
		t.Fatalf("ticketTestCmd of 300 runes = (%q, %v), want it unchanged and nil", got, err)
	}
	_, err = ticketTestCmd(plan.Ticket{ID: "a", TestCmd: strings.Repeat("é", 301)})
	want := "ticket a: test_cmd: at most 300 characters, got 301"
	if err == nil || err.Error() != want {
		t.Fatalf("ticketTestCmd of 301 runes = %v, want %q", err, want)
	}
}

// TestF4CutRunesInvalidUTF8 pins the length test of cutRunes at exactly the
// rune count: an invalid byte makes the rune slice differ from the input, so a
// cut at the full count must still return the input unchanged.
func TestF4CutRunesInvalidUTF8(t *testing.T) {
	s := strings.Repeat("a", 9) + string([]byte{0xff})
	if n := utf8.RuneCountInString(s); n != 10 {
		t.Fatalf("RuneCountInString = %d, want 10", n)
	}
	if s == string([]rune(s)) {
		t.Fatal("the invalid byte survived the rune round trip, so this case cannot tell the two cuts apart")
	}
	if got := cutRunes(s, 10); got != s {
		t.Fatalf("cutRunes at exactly the rune count = %q, want the input unchanged", got)
	}
	valid := "abcdefghij"
	for _, tc := range []struct {
		n    int
		want string
	}{
		{9, "abcdefghi"},
		{10, valid},
		{11, valid},
	} {
		if got := cutRunes(valid, tc.n); got != tc.want {
			t.Errorf("cutRunes(%q, %d) = %q, want %q", valid, tc.n, got, tc.want)
		}
	}
}

// TestF4CutBytesLeadingContinuation pins the loop guard of cutBytes: a cut
// that lands on continuation bytes walks back to zero and returns empty
// instead of indexing before the string.
func TestF4CutBytesLeadingContinuation(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("cutBytes panicked on leading continuation bytes: %v", r)
		}
	}()
	if got := cutBytes("\x80\x80\x80", 2); got != "" {
		t.Fatalf("cutBytes of three continuation bytes at 2 = %q, want empty", got)
	}
}

// TestF4PhasePanesSet pins set: an empty set ignores the pane, a set with
// panes replaces the newest one, and an empty pane replaces nothing.
func TestF4PhasePanesSet(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	empty := &phasePanes{}
	empty.set("p")
	if err := empty.close(ctx, e.deps); err != nil {
		t.Fatalf("close of an empty set = %v, want nil", err)
	}
	if len(e.herdr.closed) != 0 {
		t.Fatalf("ClosePane calls after an empty set = %v, want none", e.herdr.closed)
	}

	replaced := &phasePanes{}
	replaced.add("a")
	replaced.add("b")
	replaced.set("c")
	if err := replaced.close(ctx, e.deps); err != nil {
		t.Fatalf("close after set(c) = %v, want nil", err)
	}
	if want := []string{"a", "c"}; !slices.Equal(e.herdr.closed, want) {
		t.Fatalf("ClosePane calls after set(c) = %v, want %v", e.herdr.closed, want)
	}

	e.herdr.closed = nil
	kept := &phasePanes{}
	kept.add("a")
	kept.add("b")
	kept.set("")
	if err := kept.close(ctx, e.deps); err != nil {
		t.Fatalf("close after set(\"\") = %v, want nil", err)
	}
	if want := []string{"a", "b"}; !slices.Equal(e.herdr.closed, want) {
		t.Fatalf("ClosePane calls after set(\"\") = %v, want %v", e.herdr.closed, want)
	}
}

// TestF4FixReportID pins the report id awaitFix returns: the id of the report
// event it just recorded, not zero.
func TestF4FixReportID(t *testing.T) {
	e := newEnv(t)
	id, err := e.led.NewTask("F4 fix report", TierOneShot, "t/1-f4-fix-report")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := report.Write(e.reportDir, id, "", "fixed it"); err != nil {
		t.Fatalf("write the fix report: %v", err)
	}
	runs := newRunBook(e.led)
	runID, err := runs.start(id, "code-writer", "fake", "m", "pane-1", "")
	if err != nil {
		t.Fatalf("start the fix run: %v", err)
	}
	s := reviewStep{
		id: id, dir: t.TempDir(), req: Request{Harness: "fake"}, runs: runs,
		note: func(kind, line string) error { return e.led.AddEvent(id, kind, line) },
	}
	reportID, err := e.deps.awaitFix(context.Background(), s, "pane-1", runID)
	if err != nil {
		t.Fatalf("awaitFix: %v", err)
	}
	if reportID <= 0 {
		t.Fatalf("awaitFix report id = %d, want the id of the recorded report event", reportID)
	}
	events, err := e.led.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var want int64
	for _, ev := range events {
		if ev.Kind == "report" {
			want = ev.ID
		}
	}
	if want == 0 {
		t.Fatal("no report event was recorded")
	}
	if reportID != want {
		t.Fatalf("awaitFix report id = %d, want the report event id %d", reportID, want)
	}
}

// TestF4FixedCheckpointError pins the checkpoint write of fixDone: a Head
// failure there is returned as an outside cause and writes no fixed
// checkpoint.
func TestF4FixedCheckpointError(t *testing.T) {
	sentinel := errors.New("head failed")
	e := newEnv(t)
	id, err := e.led.NewTask("F4 fixed checkpoint", TierOneShot, "t/1-f4-fixed")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	e.deps.TestRunner = func(context.Context, string, string) (string, error) { return "ok", nil }
	git := &f4bHeadErrGit{fakeGit: e.git, err: sentinel}
	e.deps.Git = git
	s := reviewStep{
		id: id, repo: e.repo, dir: t.TempDir(), base: "main", branch: "t/1-f4-fixed",
		req:  Request{Harness: "fake", Model: "m", Effort: "high"},
		note: func(kind, line string) error { return e.led.AddEvent(id, kind, line) },
	}
	err = e.deps.fixDone(context.Background(), s, "fake-test", 42, "test failed after the review fix", "out of scope after the review fix")
	if err == nil {
		t.Fatal("fixDone = nil, want the Head error")
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("fixDone error = %v, want the Head sentinel", err)
	}
	if !isOutside(err) {
		t.Fatalf("fixDone error = %v, want an outside cause", err)
	}
	if git.calls != 1 {
		t.Fatalf("Head calls = %d, want 1 (the checkpoint only)", git.calls)
	}
	for _, cp := range checkpoints(t, e.led, id) {
		if cp.Stage == "fixed" {
			t.Fatal("a fixed checkpoint was written after the Head failure")
		}
	}
}
