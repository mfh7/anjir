package app_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestRunStopsWhenReviewerRoundUnderLine: a reviewer lane that comes under its
// ask line between the brief round and the review stops the task outside, with
// one open question and no reviewer run, so the round never starts.
func TestRunStopsWhenReviewerRoundUnderLine(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1")+rosterLane("pi", "m2"), &stderr)
	q := newQuotaRead(map[string]int{"claude/m1": 80, "pi/m2": 80}, nil)
	a := quotaApp(t, f, &stderr, q)
	work := workerCommitsAndReports(t, a, repo)
	reviewerRan := false
	f.onRun = func(cwd, cmd string) {
		if !strings.Contains(cmd, "read-only reviewer") {
			work(cwd, cmd)
			// The review's read comes later, when the window has run out.
			q.percent["pi/m2"] = 5
			return
		}
		m := reportRef.FindStringSubmatch(cmd)
		if m == nil {
			t.Fatalf("reviewer command has no report instruction: %s", cmd)
		}
		if !strings.Contains(cmd, "BRIEF of a task") {
			reviewerRan = true
		}
		if err := a.ReportWithRole(repo, m[1], "reviewer", "looks right\nVERDICT: OK"); err != nil {
			t.Fatalf("reviewer report: %v", err)
		}
	}

	passBrief(t, repo, "work")
	id, err := a.Run(context.Background(), repo, flow.Request{
		Title: "Round", Prompt: "work", Tier: flow.TierReviewed, TierReason: "security",
		Reviewer: flow.Lane{Harness: "pi", Model: "m2"},
	})
	if err == nil {
		t.Fatal("Run: want the review round's stop")
	}
	led := openLedger(t, repo)
	task, err := led.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "stopped" {
		t.Fatalf("status = %q, want stopped", task.Status)
	}
	events, err := led.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var escalates []string
	for _, ev := range events {
		if ev.Kind == "escalate" {
			escalates = append(escalates, ev.Line)
		}
	}
	want := "no reviewer lane started: quota: the review round's lane pi/m2 has 5 percent left"
	if len(escalates) != 1 || !strings.HasPrefix(escalates[0], want) {
		t.Fatalf("escalate events = %q, want one starting with %q", escalates, want)
	}
	if reviewerRan {
		t.Fatal("the review round ran; want the stop before its pane")
	}
	runs, err := led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range runs {
		if run.Role == "code-reviewer" {
			t.Fatalf("runs = %+v, want no code-reviewer run", runs)
		}
	}
	ds, err := led.Decisions()
	if err != nil {
		t.Fatal(err)
	}
	prefix := "quota: continue " + id + ": the review round:"
	n := 0
	for _, d := range ds {
		if d.Open && strings.HasPrefix(d.Question, prefix) {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("open questions of the review round = %d in %+v, want one", n, ds)
	}
}
