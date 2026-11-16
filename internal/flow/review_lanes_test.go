package flow

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/report"
)

var (
	laneA = Lane{Harness: "alpha", Model: "m-a", Effort: "high"}
	laneB = Lane{Harness: "beta", Model: "m-b", Effort: "low", Actor: "act-b"}
	laneC = Lane{Harness: "gamma", Model: "m-c", Effort: "medium", Actor: "act-c"}
)

// blockLanes drives the reviewer lanes of the provider-block tests: a harness
// in blocked answers every review round with a usage-limit record, a harness in
// blockVerify only the verification round. launched logs "harness/model" of
// every reviewer launch, in order.
type blockLanes struct {
	blocked     map[string]bool
	blockVerify map[string]bool
	verifying   map[string]bool
	first       string
	second      string
	launched    []string
}

// blockEnv is a reviewer API env with the three lane harnesses and the
// routes of bl installed.
func blockEnv(t *testing.T, bl *blockLanes) env {
	t.Helper()
	e, _ := reviewerAPIEnv(t)
	for _, name := range []string{"alpha", "beta", "gamma"} {
		e.deps.Harnesses[name] = harness.Harness{
			Name: name, Cmd: name + "-agent",
			ModelArgs:  []string{"--model", "{model}"},
			EffortArgs: []string{"--effort", "{effort}"},
			PromptArgs: []string{"--prompt", "{prompt}"},
		}
	}
	bl.verifying = map[string]bool{}
	if bl.first == "" {
		bl.first = okVerdict
	}
	e.deps.ReviewerAPIError = func(h, _ string, _ time.Time) (APIRecord, bool, error) {
		if bl.blocked[h] || (bl.blockVerify[h] && bl.verifying[h]) {
			return APIRecord{ID: "b-" + h, Status: 429, Code: "usage_limit_reached"}, true, nil
		}
		return APIRecord{}, false, nil
	}
	e.herdr.onRun = func(dir string, argv []string) {
		p := argv[len(argv)-1]
		if !strings.Contains(p, reviewerMarker) {
			e.workerReports("did the thing")(dir, argv)
			return
		}
		h := agentOf(argv)
		i := slices.Index(argv, "--model")
		bl.launched = append(bl.launched, h+"/"+argv[i+1])
		text := bl.first
		if strings.Contains(p, verificationMarker) {
			bl.verifying[h] = true
			text = bl.second
		}
		if bl.blocked[h] || (bl.blockVerify[h] && bl.verifying[h]) {
			return
		}
		if m := reportID.FindStringSubmatch(p); m != nil {
			_ = report.Write(e.reportDir, m[1], "reviewer", text)
		}
	}
	return e
}

// agentOf is the harness name of a launch argv: the word ending in -agent.
func agentOf(argv []string) string {
	for _, a := range argv {
		if h, ok := strings.CutSuffix(a, "-agent"); ok {
			return h
		}
	}
	return ""
}

func blockReq(alts ...Lane) Request {
	r := reviewedReq()
	r.Reviewer = laneA
	r.ReviewerAlts = alts
	return r
}

func quietNotice(t *testing.T) *[]string {
	t.Helper()
	var got []string
	old := laneCapNotice
	laneCapNotice = func(line string) { got = append(got, line) }
	t.Cleanup(func() { laneCapNotice = old })
	return &got
}

func TestReviewProviderBlockMovesToNextLane(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := blockEnv(t, bl)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB, laneC))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want %v", bl.launched, want)
	}
	// The second launch really ran on beta with its effort.
	last := e.herdr.argvs[len(e.herdr.argvs)-1]
	if agentOf(last) != "beta" || !slices.Contains(last, "low") {
		t.Fatalf("second reviewer argv = %v, want beta with effort low", last)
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
	want := []string{"alpha/m-a//stopped/provider blocked: usage_limit_reached", "beta/m-b/act-b/done/"}
	if !slices.Equal(revs, want) {
		t.Fatalf("reviewer runs = %q, want %q", revs, want)
	}
	if got := eventLines(t, e.led, id, "lane"); len(got) != 1 || got[0] != "lane review alpha/m-a -> beta/m-b: provider blocked (usage_limit_reached)" {
		t.Fatalf("lane events = %q", got)
	}
	if got := eventLines(t, e.led, id, "cause"); len(got) != 0 {
		t.Fatalf("cause events = %q, want none", got)
	}
	if got := eventLines(t, e.led, id, "escalate"); len(got) != 0 {
		t.Fatalf("escalate events = %q, want none", got)
	}
	closedPane(t, e.herdr, "pane-2")
	closedPane(t, e.herdr, "pane-3")
}

func TestReviewProviderBlockReviewedCheckpointLane(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := blockEnv(t, bl)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	cp, ok, err := lastCheckpoint(e.led, id)
	if err != nil || !ok {
		t.Fatalf("lastCheckpoint = %v, %v", ok, err)
	}
	if cp.Harness != "beta" || cp.Model != "m-b" || cp.Effort != "low" {
		t.Fatalf("checkpoint = %+v, want the lane that reviewed (beta/m-b)", cp)
	}
}

func TestReviewProviderBlockVerifyUsesNewLane(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}, first: blockVerdict, second: verifyOK}
	e := blockEnv(t, bl)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB, laneC))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "beta/m-b", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the verification on beta %v", bl.launched, want)
	}
}

func TestReviewProviderBlockSkipsCappedLane(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := blockEnv(t, bl)
	e.project.Models = map[string]config.ModelOverride{"m-c": {MaxChangedLines: 600}}
	e.git.changedLines = 700

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneC, laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the capped gamma skipped %v", bl.launched, want)
	}
}

func TestReviewProviderBlockNoLaneLeft(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true, "beta": true, "gamma": true}}
	e := blockEnv(t, bl)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB, laneC))
	if err == nil {
		t.Fatal("Run succeeded; want a stop with no lane left")
	}
	want := "provider error: usage_limit_reached; no reviewer lane left (tried: alpha/m-a, beta/m-b, gamma/m-c); worktree kept"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want %q", err, want)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != "outside" {
		t.Fatalf("cause = %q, want outside", got)
	}
	if want := []string{"alpha/m-a", "beta/m-b", "gamma/m-c"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want each lane once", bl.launched)
	}
}

func TestReviewProviderBlockChangedLinesErrorSkipsCapped(t *testing.T) {
	notices := quietNotice(t)
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := blockEnv(t, bl)
	e.project.Models = map[string]config.ModelOverride{"m-c": {MaxChangedLines: 600}}
	e.git.changedLinesErr = errors.New("numstat failed")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneC, laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the capped gamma never picked %v", bl.launched, want)
	}
	if len(*notices) == 0 {
		t.Fatal("want a warning for the failed count")
	}

	bl2 := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e2 := blockEnv(t, bl2)
	e2.project.Models = e.project.Models
	e2.git.changedLinesErr = errors.New("numstat failed")
	if _, err := Run(context.Background(), e2.deps, e2.repo, e2.project, blockReq(laneC)); err == nil {
		t.Fatal("Run succeeded; want a stop when only a capped lane is left")
	}
	if want := []string{"alpha/m-a"}; !slices.Equal(bl2.launched, want) {
		t.Fatalf("launched = %v, want only the primary %v", bl2.launched, want)
	}
}

func TestVerifyProviderBlockStillStops(t *testing.T) {
	bl := &blockLanes{blockVerify: map[string]bool{"alpha": true}, first: blockVerdict}
	e := blockEnv(t, bl)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err == nil {
		t.Fatal("Run succeeded; want the verification's provider block to stop the task")
	}
	if strings.Contains(err.Error(), "no reviewer lane left") {
		t.Fatalf("err = %v, want today's text", err)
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

func TestBriefProviderBlockStillStops(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"other": true}}
	e := blockEnv(t, bl)
	r := briefReq()
	r.ReviewerAlts = []Lane{laneB}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err == nil {
		t.Fatal("Run succeeded; want the brief round's provider block to stop the task")
	}
	if !strings.Contains(err.Error(), "provider error: usage_limit_reached; worktree kept") || strings.Contains(err.Error(), "no reviewer lane left") {
		t.Fatalf("err = %v, want today's text", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
		t.Fatalf("lane events = %q, want none", got)
	}
}

func TestReviewTransientErrorNoSwitch(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	tr := true
	e.deps.ReviewerAPIError = func(string, string, time.Time) (APIRecord, bool, error) {
		return APIRecord{ID: "e1", Status: 503, Transient: &tr}, true, nil
	}
	silent := e.herdr.onRun
	e.herdr.onRun = func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			bl.launched = append(bl.launched, agentOf(argv))
			return
		}
		silent(dir, argv)
	}
	e.herdr.onPrompt = func(string) { _ = report.Write(e.reportDir, "T-1", "reviewer", okVerdict) }

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the primary only", bl.launched)
	}
	if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
		t.Fatalf("lane events = %q, want none", got)
	}
}

func TestContinueReviewProviderBlockMoves(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := blockEnv(t, bl)
	id, _ := seedStopped(t, e, blockReq(laneB, laneC))
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want %v", bl.launched, want)
	}
	if got := eventLines(t, e.led, id, "lane"); len(got) != 1 || got[0] != "lane review alpha/m-a -> beta/m-b: provider blocked (usage_limit_reached)" {
		t.Fatalf("lane events = %q", got)
	}
	cp, _, err := lastCheckpoint(e.led, id)
	if err != nil || cp.Stage != "reviewed" || cp.Harness != "beta" {
		t.Fatalf("checkpoint = %+v, %v; want reviewed on beta", cp, err)
	}
}

func TestProviderBlockTextUnchanged(t *testing.T) {
	err := outside(providerBlock{label: "401"})
	if got, want := err.Error(), "provider error: 401; worktree kept"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
	var pb providerBlock
	if !isOutside(err) || !errors.As(err, &pb) || pb.label != "401" {
		t.Fatalf("err = %#v, want outside wrapping the typed block", err)
	}
	wrapped := reportCause(errors.Join(errors.New("wait for report"), err))
	if !errors.As(wrapped, &pb) {
		t.Fatal("the typed block is lost through reportCause")
	}
}

// windowAroundNow returns a not_during window that contains the current time.
func windowAroundNow() string {
	now := time.Now().UTC()
	off := 12*time.Hour - time.Duration(now.Hour())*time.Hour - time.Duration(now.Minute())*time.Minute
	for off >= 12*time.Hour {
		off -= 24 * time.Hour
	}
	for off < -12*time.Hour {
		off += 24 * time.Hour
	}
	sign := "+"
	if off < 0 {
		sign = "-"
		off = -off
	}
	return fmt.Sprintf("Sun-Sat 00:00-23:59 %s%02d:%02d", sign, int(off/time.Hour), int(off%time.Hour/time.Minute))
}

func TestFallbackSkipsModelOff(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := blockEnv(t, bl)
	e.project.Models = map[string]config.ModelOverride{
		"m-b": {NotDuring: []string{windowAroundNow()}},
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB, laneC))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "gamma/m-c"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the off lane skipped %v", bl.launched, want)
	}
}
