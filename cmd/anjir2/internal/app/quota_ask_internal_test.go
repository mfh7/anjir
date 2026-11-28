package app

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// TestReviewerAltsDropUnderAskLine: an alternative reviewer lane under its ask
// line is dropped with one line (it would run later under its line without the
// user); with the user's answer it is kept.
func TestReviewerAltsDropUnderAskLine(t *testing.T) {
	e := newSpecResolveEnv(t)
	var stderr bytes.Buffer
	q := newQuotaTable(map[string]int{"pi/m2": 5, "codex/m3": 50}, nil)
	e.a = New(Opts{Stderr: &stderr, Quota: q})
	e.p.Roster = []config.Lane{{Harness: "pi", Model: "m2"}, {Harness: "codex", Model: "m3"}}
	worker := flow.Lane{Harness: "claude", Model: "w1"}
	primary := flow.Lane{Harness: "claude", Model: "rev"}

	alts, err := e.a.reviewerAlts(context.Background(), e.l, e.p, worker, primary, "code-reviewer")
	if err != nil {
		t.Fatalf("reviewerAlts: %v", err)
	}
	if len(alts) != 1 || alts[0].Harness != "codex" || alts[0].Model != "m3" {
		t.Fatalf("alts = %+v, want only codex/m3", alts)
	}
	if want := "quota: dropped reviewer alternative pi/m2: 5 percent, under its ask line 10\n"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}

	// With the user's answer no lane asks, so the low alternative is kept.
	stderr.Reset()
	e.a = New(Opts{Stderr: &stderr, Quota: q, QuotaOK: "D-1"})
	prefix := `quota: run "Alts":`
	if _, err := e.l.AddDecision(prefix+" pi/m2 5 percent left (ask line 10): launch it anyway?", "yes", "user", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	id, err := e.a.checkQuotaOK(e.l, prefix)
	if err != nil {
		t.Fatalf("checkQuotaOK: %v", err)
	}
	e.a.quotaOK = id
	alts, err = e.a.reviewerAlts(context.Background(), e.l, e.p, worker, primary, "code-reviewer")
	if err != nil {
		t.Fatalf("reviewerAlts with the answer: %v", err)
	}
	if len(alts) != 2 || alts[0].Model != "m2" || alts[1].Model != "m3" {
		t.Fatalf("alts = %+v, want pi/m2 and codex/m3", alts)
	}
	if strings.Contains(stderr.String(), "dropped reviewer alternative") {
		t.Errorf("stderr = %q, want no drop line", stderr.String())
	}

	// A seat lane under its line is dropped with the same line, and no error.
	stderr.Reset()
	e.a = New(Opts{Stderr: &stderr, Quota: q})
	q.percent["claude/seat0"] = 5
	e.p.Seats = map[string]config.SeatOverride{"code-reviewer": {Harness: "claude", Model: "seat0"}}
	alts, err = e.a.reviewerAlts(context.Background(), e.l, e.p, worker, primary, "code-reviewer")
	if err != nil {
		t.Fatalf("reviewerAlts with a low seat lane: %v", err)
	}
	for _, alt := range alts {
		if alt.Model == "seat0" {
			t.Fatalf("alts = %+v, want the low seat lane dropped", alts)
		}
	}
	if want := "quota: dropped reviewer alternative claude/seat0: 5 percent, under its ask line 10\n"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

// TestReviewerAltsDropUnderAskLineActor: a reviewer seat that runs an actor
// whose workstations are all under their ask lines names the workstation it
// dropped, not the unfilled seat lane the actor fill returned (G9).
func TestReviewerAltsDropUnderAskLineActor(t *testing.T) {
	e := newSpecResolveEnv(t)
	var stderr bytes.Buffer
	q := newQuotaTable(map[string]int{"pi/actor-model": 5}, nil)
	e.a = New(Opts{Stderr: &stderr, Quota: q})
	e.p.Actors = []config.Actor{{Name: "Reviewer", Model: "actor-model", Workstations: []string{"pi"}}}
	e.p.Seats = map[string]config.SeatOverride{"code-reviewer": {Actor: "Reviewer"}}
	worker := flow.Lane{Harness: "claude", Model: "w1"}
	primary := flow.Lane{Harness: "claude", Model: "rev"}

	alts, err := e.a.reviewerAlts(context.Background(), e.l, e.p, worker, primary, "code-reviewer")
	if err != nil {
		t.Fatalf("reviewerAlts: %v", err)
	}
	if len(alts) != 0 {
		t.Fatalf("alts = %+v, want none", alts)
	}
	if want := "quota: dropped reviewer alternative pi/actor-model: 5 percent, under its ask line 10\n"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

// TestBriefLaneUnderAskLineNoReviewer: a brief reviewer lane under its ask line
// with no fallback leaves the brief round without a reviewer, in one line; the
// run goes on (O2 a).
func TestBriefLaneUnderAskLineNoReviewer(t *testing.T) {
	e := newBriefLaneEnv(t)
	var stderr bytes.Buffer
	q := newQuotaTable(map[string]int{"claude/m1": 5}, nil)
	e.a = New(Opts{Stderr: &stderr, Quota: q})
	e.p.Seats = map[string]config.SeatOverride{"brief-reviewer": {Harness: "claude", Model: "m1"}}
	req := flow.Request{Title: "One", Prompt: "work", Harness: "pi", Model: "m2", ReviewerSeat: "code-reviewer"}

	got, err := e.a.briefLane(context.Background(), e.l, e.p, req)
	if err != nil {
		t.Fatalf("briefLane: %v", err)
	}
	if got.BriefReviewer != (flow.Lane{}) {
		t.Fatalf("BriefReviewer = %+v, want none", got.BriefReviewer)
	}
	if want := "quota: no lane at or above its ask line: claude/m1: 5 percent, under its ask line 10; the brief round has no reviewer\n"; stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

// TestRunFallbackNotifiesUserOnce: the writer's and the reviewer's fallbacks of
// one run tell the user once, with the writer's line; a run with no fallback
// tells nobody (E1 O3 b). The notifier seam is package-internal, so the test
// drives the two fallbacks a run makes through givenLane.
func TestRunFallbackNotifiesUserOnce(t *testing.T) {
	u := &fakeUserNotifier{}
	useUserNotifier(t, u, &noticeSender{})
	var stderr bytes.Buffer
	q := newQuotaTable(map[string]int{"claude/m1": 0, "pi/m2": 0, "codex/m3": 80, "claude/m4": 80}, nil)
	a := New(Opts{Stderr: &stderr, Quota: q})
	repo := t.TempDir()
	a.beginRun(repo)
	p := config.Project{}

	if _, _, err := a.givenLane(context.Background(), nil, p, flow.Lane{Harness: "claude", Model: "m1"}, []config.Lane{{Harness: "codex", Model: "m3"}}, ""); err != nil {
		t.Fatalf("writer fallback: %v", err)
	}
	if _, _, err := a.givenLane(context.Background(), nil, p, flow.Lane{Harness: "pi", Model: "m2"}, []config.Lane{{Harness: "claude", Model: "m4"}}, ""); err != nil {
		t.Fatalf("reviewer fallback: %v", err)
	}
	if len(u.calls) != 1 {
		t.Fatalf("notifications = %d, want 1", len(u.calls))
	}
	body := u.calls[0].body
	if want := "claude/m1 has 0 percent left; falling back in roster order to codex/m3"; !strings.Contains(body, want) {
		t.Errorf("notice = %q, want %q", body, want)
	}
	if strings.Contains(body, "quota: ") {
		t.Errorf("notice = %q, want the line without its prefix", body)
	}

	// A lane at or above its line is no fallback: the run tells nobody.
	u.calls = nil
	a.beginRun(repo)
	if _, _, err := a.givenLane(context.Background(), nil, p, flow.Lane{Harness: "claude", Model: "m4"}, nil, ""); err != nil {
		t.Fatalf("kept lane: %v", err)
	}
	if len(u.calls) != 0 {
		t.Fatalf("notifications = %d, want none without a fallback", len(u.calls))
	}
}

// TestQuotaYes: quotaYes takes the yes words as an answer's first word, after
// lower-casing and trimming punctuation, and nothing else.
func TestQuotaYes(t *testing.T) {
	for _, answer := range []string{
		"yes", "y", "ya", "iya", "ok", "oke", "boleh", "lanjut", "setuju",
		"lanjutkan", "silakan",
		"Yes.", "ya, lanjut", "OK!", `"iya" translation (added): yes`,
		"Silakan.", "lanjutkan, gas",
	} {
		if !quotaYes(answer) {
			t.Errorf("quotaYes(%q) = false, want true", answer)
		}
	}
	for _, answer := range []string{
		"no", "tidak", "nanti dulu", "yesterday", "gas", "", " ",
		"jalan", "mulai", "jalan dulu nanti",
	} {
		if quotaYes(answer) {
			t.Errorf("quotaYes(%q) = true, want false", answer)
		}
	}
}
