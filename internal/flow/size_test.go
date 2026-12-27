package flow

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// sizeOneShot is a one-shot request whose run lands the work: the counting
// tests take a one-shot unless the reviewed tier is the point, so the review's
// lane pick never reads a count of its own.
func sizeOneShot() Request {
	return Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"}
}

// overCapFiles is a per-file count of 15 changed lines, over the cap of 10 the
// counting tests set.
func overCapFiles() map[string]int { return map[string]int{"a.go": 8, "a_test.go": 7} }

// TestSizeOverCapStopsBeforeReview: a reviewed run over the ticket cap stops
// after the gate, before a reviewer is launched or anything lands.
func TestSizeOverCapStopsBeforeReview(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.project.Size.MaxChangedLines = 10
	e.git.linesByFile = overCapFiles()
	e.herdr.onRun = routeRuns(e, e.workerReports("did it"), okVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil || !strings.Contains(err.Error(), "size: ") {
		t.Fatalf("Run error = %v, want the size stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "escalate")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.HasPrefix(esc[0], "size: 15 changed lines (code and tests) over the ticket cap 10") {
		t.Fatalf("escalate = %q, want the size stop", esc)
	}
	if !strings.Contains(esc[0], "worktree kept at") {
		t.Fatalf("escalate does not keep the worktree: %q", esc[0])
	}
	wantCause(t, e.led, id, causeUnset)
	if e.herdr.runs != 1 || e.herdr.panes != 1 {
		t.Fatalf("runs = %d, panes = %d; want the worker only", e.herdr.runs, e.herdr.panes)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}

// TestSizeOverCapStopsOneShotBeforeLand: a one-shot run over the cap stops
// before its land.
func TestSizeOverCapStopsOneShotBeforeLand(t *testing.T) {
	e := newEnv(t)
	e.project.Size.MaxChangedLines = 10
	e.git.linesByFile = overCapFiles()
	e.herdr.onRun = e.workerReports("did it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, sizeOneShot())
	if err == nil || !strings.Contains(err.Error(), "size: ") {
		t.Fatalf("Run error = %v, want the size stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.HasPrefix(esc[0], "size: 15 changed lines (code and tests) over the ticket cap 10") {
		t.Fatalf("escalate = %q, want the size stop", esc)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}

// TestSizeAtCapAndOffProceed: a count equal to the cap lands, and a cap of 0
// is off and reads no count at all.
func TestSizeAtCapAndOffProceed(t *testing.T) {
	t.Run("at cap", func(t *testing.T) {
		e := newEnv(t)
		e.project.Size.MaxChangedLines = 10
		e.git.linesByFile = map[string]int{"a.go": 6, "a_test.go": 4}
		e.herdr.onRun = e.workerReports("did it")

		id, err := Run(context.Background(), e.deps, e.repo, e.project, sizeOneShot())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if len(e.git.landed) != 1 {
			t.Fatalf("landed = %v, want one landing", e.git.landed)
		}
	})
	t.Run("off", func(t *testing.T) {
		e := newEnv(t) // the project's Size is zero: the cap is off
		e.git.linesByFile = map[string]int{"a.go": 100}
		e.herdr.onRun = e.workerReports("did it")

		id, err := Run(context.Background(), e.deps, e.repo, e.project, sizeOneShot())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if e.git.linesByFileCalls != 0 {
			t.Fatalf("count calls = %d, want none with the cap off", e.git.linesByFileCalls)
		}
		if len(e.git.landed) != 1 {
			t.Fatalf("landed = %v, want one landing", e.git.landed)
		}
	})
}

// TestSizeExcludeGlobs: a file under an exclude glob is left out of the count,
// so the same run lands.
func TestSizeExcludeGlobs(t *testing.T) {
	e := newEnv(t)
	e.project.Size.MaxChangedLines = 10
	e.project.Size.Exclude = []string{"gen/**"}
	e.git.linesByFile = map[string]int{"gen/x.go": 50, "a.go": 5}
	e.herdr.onRun = e.workerReports("did it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, sizeOneShot())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}

// TestSizeCountErrorStopsOutside: a failed count stops the task outside, so a
// continue would retry it.
func TestSizeCountErrorStopsOutside(t *testing.T) {
	e := newEnv(t)
	e.project.Size.MaxChangedLines = 10
	e.git.linesByFileErr = errors.New("git diff --numstat -z main...HEAD: exit status 128")
	e.herdr.onRun = e.workerReports("did it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, sizeOneShot())
	if err == nil || !strings.Contains(err.Error(), "changed-line count failed") {
		t.Fatalf("Run error = %v, want the count failure", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantCause(t, e.led, id, causeOutside)
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.HasPrefix(esc[0], "size: the ticket's changed-line count failed") {
		t.Fatalf("escalate = %q, want the count failure", esc)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}

// TestSizeCheckedAtContinue: a reviewed task continued from its "tested"
// checkpoint is counted before the reviewer is launched.
func TestSizeCheckedAtContinue(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.project.Size.MaxChangedLines = 10
	e.git.linesByFile = overCapFiles()
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	e.herdr.onRun = routeRuns(e, e.workerReports("did it"), okVerdict)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err == nil || !strings.Contains(err.Error(), "size: ") {
		t.Fatalf("Continue error = %v, want the size stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.HasPrefix(esc[0], "size: 15 changed lines (code and tests) over the ticket cap 10") {
		t.Fatalf("escalate = %q, want the size stop", esc)
	}
	if e.herdr.runs != 0 || e.herdr.panes != 0 {
		t.Fatalf("runs = %d, panes = %d; the reviewer must not launch", e.herdr.runs, e.herdr.panes)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}

// TestSizeCheckedAtOneShotContinue: a one-shot continued from its "tested"
// checkpoint is counted on the way to the land, and a continue from a
// post-review checkpoint is not counted again.
func TestSizeCheckedAtOneShotContinue(t *testing.T) {
	t.Run("over cap", func(t *testing.T) {
		e := newEnv(t)
		e.project.Size.MaxChangedLines = 10
		e.git.linesByFile = overCapFiles()
		id, _ := seedStopped(t, e, sizeOneShot())
		addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
		addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})

		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err == nil || !strings.Contains(err.Error(), "size: ") {
			t.Fatalf("Continue error = %v, want the size stop", err)
		}
		wantStatus(t, e.led, id, "stopped")
		esc := eventLines(t, e.led, id, "escalate")
		if len(esc) != 1 || !strings.HasPrefix(esc[0], "size: 15 changed lines (code and tests) over the ticket cap 10") {
			t.Fatalf("escalate = %q, want the size stop", esc)
		}
		if len(e.git.landed) != 0 {
			t.Fatalf("landed = %v, want nothing landed", e.git.landed)
		}
	})
	t.Run("under cap", func(t *testing.T) {
		e := newEnv(t)
		e.project.Size.MaxChangedLines = 10
		e.git.linesByFile = map[string]int{"a.go": 4}
		id, _ := seedStopped(t, e, sizeOneShot())
		addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
		addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})

		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if len(e.git.landed) != 1 {
			t.Fatalf("landed = %v, want one landing", e.git.landed)
		}
	})
	t.Run("after the review", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		e.project.Size.MaxChangedLines = 10
		e.git.linesByFile = overCapFiles()
		id, _ := seedStopped(t, e, reviewedReq())
		addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
		addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
		addCheckpoint(t, e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", Harness: "other", Model: "rev-model"})
		addCheckpoint(t, e, id, checkpoint{Stage: "fixed", SHA: "sha-1", Harness: "fake", FixUsed: true})
		addCheckpoint(t, e, id, checkpoint{Stage: "verified", SHA: "sha-1", Harness: "other", Model: "rev-model"})

		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if e.git.linesByFileCalls != 0 {
			t.Fatalf("count calls = %d, want none after a review", e.git.linesByFileCalls)
		}
		if len(e.git.landed) != 1 {
			t.Fatalf("landed = %v, want one landing", e.git.landed)
		}
	})
}

// TestSizeStopNamesTestLinesAndSizeOK: the stop line names the test and other
// line counts and the --size-ok command, with the real task id.
func TestSizeStopNamesTestLinesAndSizeOK(t *testing.T) {
	e := newEnv(t)
	e.project.Size.MaxChangedLines = 10
	e.project.Size.Exclude = []string{"gen/**"}
	e.git.linesByFile = map[string]int{"a.go": 8, "a_test.go": 7, "gen/x_test.go": 5}
	e.herdr.onRun = e.workerReports("did it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, sizeOneShot())
	if err == nil || !strings.Contains(err.Error(), "size: ") {
		t.Fatalf("Run error = %v, want the size stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	esc := eventLines(t, e.led, id, "escalate")
	want := "size: 15 changed lines (code and tests) over the ticket cap 10: 7 in test files, 8 in other files; split the ticket by testable behaviour, or if it cannot be split, get a yes to a decision whose question starts with \"size: continue " + id + ":\" and run anjir2 continue " + id + " --size-ok D-n"
	if len(esc) != 1 || !strings.HasPrefix(esc[0], want) {
		t.Fatalf("escalate = %q, want %q", esc, want)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}

// TestSizeOverCapKeptByDecision: a request that carries the decision letting
// the ticket go over its cap goes on to its review and lands, and one dispatch
// line records which decision kept the change. The same count without the
// decision stops the task, as TestSizeOverCapStopsBeforeReview pins.
func TestSizeOverCapKeptByDecision(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.project.Size.MaxChangedLines = 10
	e.git.linesByFile = overCapFiles()
	e.herdr.onRun = routeRuns(e, e.workerReports("did it"), okVerdict)
	req := reviewedReq()
	req.SizeOK = "D-7"

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	const kept = "size: 15 changed lines (code and tests) over the ticket cap 10, kept by D-7"
	lines := eventLines(t, e.led, id, "dispatch")
	found := 0
	for _, line := range lines {
		if line == kept {
			found++
		}
	}
	if found != 1 {
		t.Fatalf("dispatch lines = %q, want the kept line once", lines)
	}
}

// TestSizeStopNamesNoReviewerLane: a reviewed task over its ticket cap says in
// the size stop when no reviewer lane's cap covers the change, whole or split,
// so the size yes alone would stop the task again at the review.
func TestSizeStopNamesNoReviewerLane(t *testing.T) {
	const tail = "; name one that does in the same continue, with --reviewer-harness, --reviewer-model and --decision"
	cases := []struct {
		name    string
		files   map[string]int
		exclude []string
		caps    map[string]int
		alts    []Lane
		setup   func(*Request)
		want    string
	}{
		{
			name:  "whole and split both over the cap",
			files: map[string]int{"a.go": 8, "a_test.go": 31},
			want: "; that yes alone is not enough: no reviewer lane fits 39 changed lines; " +
				"no split: the larger part has 31 changed lines and no free lane's cap covers it" + tail,
		},
		{
			name:  "no test file matches the globs",
			files: map[string]int{"a.go": 39},
			want: "; that yes alone is not enough: no reviewer lane fits 39 changed lines; " +
				"no split: no changed file matches the test globs" + tail,
		},
		{
			name:    "excluded path counts for the lane",
			files:   map[string]int{"a.go": 15, "gen/x.go": 20},
			exclude: []string{"gen/**"},
			want:    "no reviewer lane fits 35 changed lines",
		},
		{
			name:  "the whole change fits",
			files: map[string]int{"a.go": 8, "a_test.go": 22},
		},
		{
			name:  "a split fits",
			files: map[string]int{"a.go": 8, "a_test.go": 30},
		},
		{
			name:  "alternative lane has no cap",
			files: map[string]int{"a.go": 39},
			alts:  []Lane{laneB},
		},
		{
			name:  "no caps",
			files: map[string]int{"a.go": 39},
			caps:  map[string]int{},
		},
		{
			name:  "over cap waiver set",
			files: map[string]int{"a.go": 39},
			setup: func(r *Request) { r.ReviewerOverCap = "D-9" },
		},
		{
			name:  "one-shot tier",
			files: map[string]int{"a.go": 39},
			setup: func(r *Request) { r.Tier = TierOneShot },
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bl := &blockLanes{}
			e := blockEnv(t, bl)
			e.project.Size.MaxChangedLines = 10
			e.project.Size.Exclude = c.exclude
			caps := c.caps
			if caps == nil {
				caps = map[string]int{"m-a": 30}
			}
			withCaps(&e, caps)
			e.git.linesByFile = c.files
			req := blockReq(c.alts...)
			if c.setup != nil {
				c.setup(&req)
			}

			id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
			if err == nil || !strings.Contains(err.Error(), sizePrefix) {
				t.Fatalf("Run error = %v, want the size stop", err)
			}
			wantStatus(t, e.led, id, "stopped")
			wantCause(t, e.led, id, causeUnset)
			esc := eventLines(t, e.led, id, "escalate")
			note := "; worktree kept at " + filepath.Join(e.project.WorktreesDir, id)
			if len(esc) != 1 || !strings.HasPrefix(esc[0], sizePrefix) || !strings.HasSuffix(esc[0], note) {
				t.Fatalf("escalate = %q, want one size stop ending in %q", esc, note)
			}
			reason, _ := strings.CutSuffix(esc[0], note)
			if n := utf8.RuneCountInString(reason); n > 700 {
				t.Fatalf("reason has %d runes, want at most 700: %q", n, reason)
			}
			if c.want == "" {
				if strings.Contains(esc[0], "no reviewer lane fits") {
					t.Fatalf("escalate = %q, want no reviewer-lane part", esc[0])
				}
				return
			}
			if !strings.Contains(esc[0], c.want) {
				t.Fatalf("escalate = %q, want it to contain %q", esc[0], c.want)
			}
		})
	}
}
