package flow

import (
	"context"
	"strings"
	"testing"
)

// TestBriefPassedSkipsLaunchRound: a launch of a passed prompt and scope skips
// its brief round.
func TestBriefPassedSkipsLaunchRound(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	review, err := Run(context.Background(), e.deps, e.repo, e.project, briefOnlyReq())
	if err != nil {
		t.Fatalf("brief-only Run: %v", err)
	}
	got, ok, err := e.led.Setting(BriefPassedKey(briefReq().Prompt, briefReq().Scope))
	if err != nil || !ok || got != review {
		t.Fatalf("passed setting = %q, %v, %v; want %s", got, ok, err, review)
	}

	e.herdr.panes, e.herdr.runs = 0, 0
	next, err := Run(context.Background(), e.deps, e.repo, e.project, briefReq())
	if err != nil {
		t.Fatalf("launch Run: %v", err)
	}
	wantStatus(t, e.led, next, "done")
	if e.herdr.runs != 1 {
		t.Fatalf("launches = %d, want only the writer", e.herdr.runs)
	}
	verdicts := eventLines(t, e.led, next, "verdict")
	if len(verdicts) == 0 || verdicts[0] != "brief: skipped, passed in "+review {
		t.Fatalf("verdict events = %q, want first %q", verdicts, "brief: skipped, passed in "+review)
	}
}

// A stored pass outranks the missing reviewer lane as the skip reason.
func TestBriefPassedNoReviewerRecordsPass(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	review, err := Run(context.Background(), e.deps, e.repo, e.project, briefOnlyReq())
	if err != nil {
		t.Fatalf("brief-only Run: %v", err)
	}

	var notice strings.Builder
	old := briefNotice
	briefNotice = func(line string) { notice.WriteString(line + "\n") }
	t.Cleanup(func() { briefNotice = old })
	e.herdr.panes, e.herdr.runs = 0, 0
	r := briefReq()
	r.BriefReviewer = Lane{}
	next, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("launch Run: %v", err)
	}
	wantStatus(t, e.led, next, "done")
	if e.herdr.runs != 1 {
		t.Fatalf("launches = %d, want only the writer", e.herdr.runs)
	}
	want := "brief: skipped, passed in " + review
	if got := eventLines(t, e.led, next, "verdict"); len(got) == 0 || got[0] != want {
		t.Fatalf("verdict events = %q, want first %q", got, want)
	}
	if got := notice.String(); got != "brief review skipped: the same brief passed the brief round of "+review+"\n" {
		t.Fatalf("notice = %q, want only the passed notice", got)
	}
}

// TestBriefPassedNeedsOKAndSamePrompt: only an OK round passes, and only for
// the same prompt and scope.
func TestBriefPassedNeedsOKAndSamePrompt(t *testing.T) {
	t.Run("blocking records nothing", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)
		if _, err := Run(context.Background(), e.deps, e.repo, e.project, briefOnlyReq()); err == nil {
			t.Fatal("brief-only Run: want the blocking error")
		}
		if _, ok, err := e.led.Setting(BriefPassedKey(briefReq().Prompt, briefReq().Scope)); err != nil || ok {
			t.Fatalf("passed setting found = %v (err %v), want none", ok, err)
		}
	})
	t.Run("skipped records nothing", func(t *testing.T) {
		e := newEnv(t)
		e.herdr.onRun = e.workerReports("did the thing")
		r := briefOnlyReq()
		r.BriefReviewer = Lane{}
		if _, err := Run(context.Background(), e.deps, e.repo, e.project, r); err != nil {
			t.Fatalf("brief-only Run: %v", err)
		}
		if _, ok, err := e.led.Setting(BriefPassedKey(r.Prompt, r.Scope)); err != nil || ok {
			t.Fatalf("passed setting found = %v (err %v), want none", ok, err)
		}
	})
	for _, tc := range []struct {
		name   string
		change func(*Request)
	}{
		{"other prompt reviews", func(r *Request) { r.Prompt += " and log it" }},
		{"other scope reviews", func(r *Request) { r.Scope = []string{"b.go"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			withOther(&e)
			e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
			if _, err := Run(context.Background(), e.deps, e.repo, e.project, briefOnlyReq()); err != nil {
				t.Fatalf("brief-only Run: %v", err)
			}
			e.herdr.panes, e.herdr.runs = 0, 0
			r := briefReq()
			tc.change(&r)
			next, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			if err != nil {
				t.Fatalf("launch Run: %v", err)
			}
			if e.herdr.runs != 2 {
				t.Fatalf("launches = %d, want the brief reviewer and the writer", e.herdr.runs)
			}
			if got := eventLines(t, e.led, next, "verdict"); len(got) == 0 || got[0] != "brief: OK" {
				t.Fatalf("verdict events = %q, want first brief: OK", got)
			}
		})
	}
}
