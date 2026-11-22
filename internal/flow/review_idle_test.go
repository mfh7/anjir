package flow

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/report"
)

// idleLanesEnv is blockEnv with the reviewer's pane rule on and no API error
// source: a harness in bl.blocked stays silent and idle, so its round leaves the
// lane once its reviewer has been idle twice.
func idleLanesEnv(t *testing.T, bl *blockLanes) env {
	t.Helper()
	e := blockEnv(t, bl)
	e.deps.ReviewerAPIError = nil
	e.deps.ReviewerIdleStall = true
	return e
}

func TestReviewIdleTwiceMovesToNextLane(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := idleLanesEnv(t, bl)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want %v", bl.launched, want)
	}
	if got := e.herdr.interrupts; len(got) != 1 || got[0] != "pane-2" {
		t.Fatalf("interrupts = %v, want the alpha reviewer pane once", got)
	}
	want := "lane review alpha/m-a -> beta/m-b: reviewer idle twice (stall after 50ms)"
	if got := eventLines(t, e.led, id, "lane"); len(got) != 1 || got[0] != want {
		t.Fatalf("lane events = %q, want %q", got, want)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	var revs []string
	for _, r := range runs {
		if r.Role == "code-reviewer" {
			revs = append(revs, r.Harness+"/"+r.Model+"/"+r.Actor.String+"/"+r.Status+"/"+r.Reason.String)
		}
	}
	if want := []string{"alpha/m-a//stopped/stalled", "beta/m-b/act-b/done/"}; !slices.Equal(revs, want) {
		t.Fatalf("reviewer runs = %q, want %q", revs, want)
	}
	// An idle lane is not a provider block: nothing is stored for it.
	if _, _, ok, err := e.led.LastLaneBlock("alpha", "m-a"); err != nil || ok {
		t.Fatalf("LastLaneBlock(alpha, m-a) = %v, %v; want no block", ok, err)
	}
	if got := eventLines(t, e.led, id, "cause"); len(got) != 0 {
		t.Fatalf("cause events = %q, want none", got)
	}
}

func TestReviewIdleNoLaneLeftStops(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true, "beta": true}}
	e := idleLanesEnv(t, bl)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err == nil {
		t.Fatal("Run succeeded; want a stop with no lane left")
	}
	want := "stalled: reviewer idle for 50ms after the interrupt; no reviewer lane left (tried: alpha/m-a, beta/m-b); worktree kept"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want %q", err, want)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != "outside" {
		t.Fatalf("cause = %q, want outside", got)
	}
	if want := []string{"alpha/m-a", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want each lane once", bl.launched)
	}
}

func TestReviewIdleNoAltsStops(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := idleLanesEnv(t, bl)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq())
	if err == nil {
		t.Fatal("Run succeeded; want the idle reviewer to stop the task")
	}
	want := "stalled: reviewer idle for 50ms after the interrupt"
	if !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "no reviewer lane left") {
		t.Fatalf("err = %v, want the idle stop %q and no lane text", err, want)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != "outside" {
		t.Fatalf("cause = %q, want outside", got)
	}
	if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
		t.Fatalf("lane events = %q, want none", got)
	}
}

func TestReviewIdleThenBlockedLaneSkipStays(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := idleLanesEnv(t, bl)
	seedLaneBlock(t, e, laneB, "usage_limit_reached")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB, laneC))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "gamma/m-c"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the blocked beta skipped %v", bl.launched, want)
	}
	lanes := eventLines(t, e.led, id, "lane")
	if len(lanes) != 2 || !strings.Contains(lanes[0], "beta/m-b skipped: provider blocked at ") ||
		lanes[1] != "lane review alpha/m-a -> gamma/m-c: reviewer idle twice (stall after 50ms)" {
		t.Fatalf("lane events = %q, want the skip line then the idle switch", lanes)
	}
}

func TestBriefRoundIdleMovesToNextLane(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := idleLanesEnv(t, bl)
	r := briefReq()
	r.BriefReviewer = laneA
	r.ReviewerAlts = []Lane{laneB}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want %v", bl.launched, want)
	}
	want := "lane brief alpha/m-a -> beta/m-b: reviewer idle twice (stall after 50ms)"
	if got := eventLines(t, e.led, id, "lane"); len(got) != 1 || got[0] != want {
		t.Fatalf("lane events = %q, want %q", got, want)
	}
}

func TestSplitPartIdleMovesToNextLane(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := idleLanesEnv(t, bl)
	var launched []string
	e.herdr.onRun = func(dir string, argv []string) {
		p := argv[len(argv)-1]
		if !strings.Contains(p, reviewerMarker) {
			e.workerReports("did the thing")(dir, argv)
			return
		}
		h := agentOf(argv)
		launched = append(launched, h+"/"+modelOf(argv))
		if h == "alpha" {
			return // the idle lane: no report, no verdict
		}
		if m := reportID.FindStringSubmatch(p); m != nil {
			_ = report.Write(e.reportDir, m[1], "reviewer", okVerdict)
		}
	}
	s := splitStep(t, e, blockReq(laneB, laneC), &reviewSplit{
		a:      splitPart{paths: []string{"internal/a.go"}, lines: 300},
		b:      splitPart{paths: []string{"internal/a_test.go"}, lines: 212},
		larger: 300,
	}, map[string]int{"m-a": 400, "m-b": 200, "m-c": 400})

	v, err := splitRound(t, e, &s)
	if err != nil {
		t.Fatalf("reviewLanes: %v", err)
	}
	if !v.ok {
		t.Fatalf("verdict = %+v, want OK from the lane that redid both parts", v)
	}
	if want := []string{"alpha/m-a", "gamma/m-c", "gamma/m-c"}; !slices.Equal(launched, want) {
		t.Fatalf("launched = %v, want beta's cap passed over and both parts redone on gamma %v", launched, want)
	}
	want := "lane review alpha/m-a -> gamma/m-c: reviewer idle twice (stall after 50ms)"
	if got := eventLines(t, e.led, s.id, "lane"); len(got) != 1 || got[0] != want {
		t.Fatalf("lane events = %q, want %q", got, want)
	}
}

func TestVerifyIdleTwiceStops(t *testing.T) {
	bl := &blockLanes{first: blockVerdict}
	e := idleLanesEnv(t, bl)
	e.herdr.onRun = func(dir string, argv []string) {
		p := argv[len(argv)-1]
		if !strings.Contains(p, reviewerMarker) {
			e.workerReports("did the thing")(dir, argv)
			return
		}
		bl.launched = append(bl.launched, agentOf(argv)+"/"+modelOf(argv))
		if strings.Contains(p, verificationMarker) {
			return // the verifier idles: no report
		}
		if m := reportID.FindStringSubmatch(p); m != nil {
			_ = report.Write(e.reportDir, m[1], "reviewer", bl.first)
		}
	}
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err == nil {
		t.Fatal("Run succeeded; want the idle verifier to stop the task")
	}
	want := "stalled: reviewer idle for 50ms after the interrupt"
	if !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "no reviewer lane left") {
		t.Fatalf("err = %v, want the idle stop %q and no lane text", err, want)
	}
	wantStatus(t, e.led, id, "stopped")
	if want := []string{"alpha/m-a", "alpha/m-a"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want no switch %v", bl.launched, want)
	}
	if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
		t.Fatalf("lane events = %q, want none", got)
	}
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != "outside" {
		t.Fatalf("cause = %q, want outside", got)
	}
}

func TestReviewWorkingPaneNotCut(t *testing.T) {
	bl := &blockLanes{}
	e := idleLanesEnv(t, bl)
	e.herdr.status = "working" // a slow round that is still running
	e.herdr.onRun = func(dir string, argv []string) {
		p := argv[len(argv)-1]
		if !strings.Contains(p, reviewerMarker) {
			e.workerReports("did the thing")(dir, argv)
			return
		}
		if m := reportID.FindStringSubmatch(p); m != nil {
			id := m[1]
			go func() {
				time.Sleep(120 * time.Millisecond) // several guard ticks, past twice the bound
				_ = report.Write(e.reportDir, id, "reviewer", okVerdict)
			}()
		}
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.herdr.interrupts) != 0 {
		t.Fatalf("interrupts = %v, want none while the pane works", e.herdr.interrupts)
	}
	if got := eventLines(t, e.led, id, "watchdog"); len(got) != 0 {
		t.Fatalf("watchdog events = %q, want none", got)
	}
}
