package flow

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// fixRound events and runs below use whole-second event times and RFC3339Nano
// run starts, as the ledger writes them.

func fixWriterRun(id int64, role, start string) ledger.Run {
	return ledger.Run{ID: id, Role: role, Status: "done", StartedAt: start}
}

func fixHandRun(id int64, start string) ledger.Run {
	r := fixWriterRun(id, "code-writer", start)
	r.Origin = ledger.OriginHand
	return r
}

// TestGateFixUsedNeedsAFailureBeforeTheRun: a writer run counts as the gate's
// fix only when it started at or after a failing test event, in the same
// second or later; a run one second earlier is a replacement writer, and a
// run of another seat never counts. A time that cannot be read on either side
// skips the pair.
func TestGateFixUsedNeedsAFailureBeforeTheRun(t *testing.T) {
	events := []ledger.Event{
		{ID: 1, Time: "2026-01-01T00:00:01Z", Kind: "test", Line: "fail: go test ./..."},
	}
	sameSecond := []ledger.Run{fixWriterRun(1, "code-writer", "2026-01-01T00:00:01.400000000Z")}
	if !gateFixUsed("code-writer", sameSecond, events) {
		t.Fatal("gateFixUsed = false, want the writer started in the fail's second to count")
	}
	oneSecondBefore := []ledger.Run{fixWriterRun(1, "code-writer", "2026-01-01T00:00:00.900000000Z")}
	if gateFixUsed("code-writer", oneSecondBefore, events) {
		t.Fatal("gateFixUsed = true, want the writer started a second before the fail to stay a replacement")
	}
	otherSeat := []ledger.Run{fixWriterRun(1, "code-reviewer", "2026-01-01T00:00:02Z")}
	if gateFixUsed("code-writer", otherSeat, events) {
		t.Fatal("gateFixUsed = true, want another seat's run to stay out")
	}
	badRun := []ledger.Run{{ID: 1, Role: "code-writer", Status: "done", StartedAt: "not-a-time"}}
	if gateFixUsed("code-writer", badRun, events) {
		t.Fatal("gateFixUsed = true, want an unparsable run start to skip the pair")
	}
	badEvent := []ledger.Event{{ID: 1, Time: "", Kind: "test", Line: "fail: go test ./..."}}
	if gateFixUsed("code-writer", sameSecond, badEvent) {
		t.Fatal("gateFixUsed = true, want an unparsable event time to skip the pair")
	}
}

// TestReviewFixUsedReadsBlockingVerdicts: a blocking review verdict and a
// blocking verification verdict both spend the review's fix round; a
// brief-round verdict never does, and neither does an OK verdict.
func TestReviewFixUsedReadsBlockingVerdicts(t *testing.T) {
	start := "2026-01-01T00:00:05Z"
	run := []ledger.Run{fixWriterRun(1, "code-writer", start)}
	for _, tt := range []struct {
		line string
		want bool
	}{
		{"VERDICT: blocking: parse drops the last byte", true},
		{"verify: VERDICT: blocking: the fix broke the build", true},
		{"brief: VERDICT: blocking: gaps in the plan", false},
		{"VERDICT: OK", false},
		{"verify: VERDICT: OK", false},
	} {
		events := []ledger.Event{{ID: 1, Time: "2026-01-01T00:00:04Z", Kind: "verdict", Line: tt.line}}
		if got := reviewFixUsed("code-writer", run, events); got != tt.want {
			t.Fatalf("reviewFixUsed(%q) = %v, want %v", tt.line, got, tt.want)
		}
	}
}

// TestScopeFailOpensTheGateFixRound: a scope-only gate failure writes only
// "scope: fail: <paths>" and opens the same gate fix round, without touching
// the review's round.
func TestScopeFailOpensTheGateFixRound(t *testing.T) {
	events := []ledger.Event{{ID: 1, Time: "2026-01-01T00:00:01Z", Kind: "test", Line: "scope: fail: outside.go"}}
	runs := []ledger.Run{fixWriterRun(1, "code-writer", "2026-01-01T00:00:01.200000000Z")}
	if !gateFixUsed("code-writer", runs, events) {
		t.Fatal("gateFixUsed = false, want the scope-only fail to open the gate fix round")
	}
	if reviewFixUsed("code-writer", runs, events) {
		t.Fatal("reviewFixUsed = true, want the scope-only fail to stay out of the review round")
	}
}

// TestPlanT538ShapeReachesTheReviewFix: a flow writer, a flow continue writer
// after an outside stop, two hand writers, a passing gate and a blocking
// review: no run answered the verdict, so the continue plans the review's fix
// round instead of stopping.
func TestPlanT538ShapeReachesTheReviewFix(t *testing.T) {
	in, log := planInputBase(t, TierReviewed)
	in.Request.Seat = "code-writer"
	log.add("dispatch", "hand writer code-writer on fake/hand-model pane hand-pane from sha-0, dirty: none")
	log.add("dispatch", "hand commit: from sha-0")
	log.checkpoint(t, checkpoint{Stage: "written", SHA: "sha-a", Harness: "fake", Model: "model-a"})
	log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake", Model: "model-a"})
	reportID := log.add("verdict", "VERDICT: blocking: parse drops the last byte")
	log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-a", ReportID: reportID, Harness: "other", Model: "rev-model"})
	in.Events = log.events
	in.Runs = []ledger.Run{
		fixWriterRun(1, "code-writer", "2026-01-01T00:00:01.100000000Z"),
		fixWriterRun(2, "code-writer", "2026-01-01T00:00:02.100000000Z"),
		fixHandRun(3, "2026-01-01T00:00:03.100000000Z"),
		fixHandRun(4, "2026-01-01T00:00:04.100000000Z"),
	}
	plan := PlanContinue(in)
	if plan.Reason != "" {
		t.Fatalf("reason = %q, want the review fix plan", plan.Reason)
	}
	if plan.Next != NextReviewFix {
		t.Fatalf("next = %q, want the review's fix round", plan.Next)
	}
	if plan.GateFixUsed || plan.ReviewFixUsed {
		t.Fatalf("gate/review fix used = %v/%v, want both rounds free", plan.GateFixUsed, plan.ReviewFixUsed)
	}
}

// TestPlanT528ShapeStopsInTheFix: a gate fail, a flow fix writer started in
// the fail's second, a blocking review, a flow review fix writer, a blocking
// verification, a hand writer and a second blocking review: both rounds are
// used, so the continue refuses instead of planning a third fix.
func TestPlanT528ShapeStopsInTheFix(t *testing.T) {
	in, log := planInputBase(t, TierReviewed)
	in.Request.Seat = "code-writer"
	log.add("test", "fail: go test ./...")                                         // second 1
	log.checkpoint(t, checkpoint{Stage: "written", SHA: "sha-a", Harness: "fake"}) // second 2
	firstID := log.add("verdict", "VERDICT: blocking: parse drops the last byte")  // second 3
	log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-a", ReportID: firstID, Harness: "other", Model: "rev-model"})
	log.checkpoint(t, checkpoint{Stage: "fixed", SHA: "sha-b", Harness: "fake"})                             // second 5
	log.add("verdict", "verify: VERDICT: blocking: the fix broke the build")                                 // second 6
	log.add("dispatch", "hand writer code-writer on fake/hand-model pane hand-pane from sha-c, dirty: none") // second 7
	log.add("dispatch", "hand commit: from sha-c")                                                           // second 8
	secondID := log.add("verdict", "VERDICT: blocking: still drops the last byte")                           // second 9
	log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-b", ReportID: secondID, Harness: "other", Model: "rev-model"})
	in.Events = log.events
	in.Tip = "sha-b"
	in.Runs = []ledger.Run{
		fixWriterRun(1, "code-writer", "2026-01-01T00:00:01.400000000Z"),
		fixWriterRun(2, "code-writer", "2026-01-01T00:00:04.100000000Z"),
		fixHandRun(3, "2026-01-01T00:00:06.500000000Z"),
	}
	if !gateFixUsed(in.Request.Seat, in.Runs, in.Events) {
		t.Fatal("gateFixUsed = false, want the fix writer of the gate fail to count")
	}
	if !reviewFixUsed(in.Request.Seat, in.Runs, in.Events) {
		t.Fatal("reviewFixUsed = false, want the review fix writer to count")
	}
	plan := PlanContinue(in)
	if plan.Next != "" || plan.Reason == "" {
		t.Fatalf("plan = %+v, want a refusal", plan)
	}
	if plan.Reason != "stopped inside the fix stage; continue cannot pick that up yet" {
		t.Fatalf("reason = %q, want the inside-the-fix refusal", plan.Reason)
	}
}

// TestPlanGateFixKeepsTheReviewFixRound: a gate fix writer answers the failing
// test, then the review blocks: the review's own round is still free, so the
// continue plans the review fix (the T-528 runs 1134 and 1139 shape).
func TestPlanGateFixKeepsTheReviewFixRound(t *testing.T) {
	in, log := planInputBase(t, TierReviewed)
	in.Request.Seat = "code-writer"
	log.add("test", "fail: go test ./...")
	log.checkpoint(t, checkpoint{Stage: "written", SHA: "sha-a", Harness: "fake"})
	log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake"})
	reportID := log.add("verdict", "VERDICT: blocking: parse drops the last byte")
	log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-a", ReportID: reportID, Harness: "other", Model: "rev-model"})
	in.Events = log.events
	in.Runs = []ledger.Run{fixWriterRun(1, "code-writer", "2026-01-01T00:00:01.400000000Z")}
	if !gateFixUsed(in.Request.Seat, in.Runs, in.Events) || reviewFixUsed(in.Request.Seat, in.Runs, in.Events) {
		t.Fatalf("gate/review fix used = %v/%v, want only the gate round spent",
			gateFixUsed(in.Request.Seat, in.Runs, in.Events), reviewFixUsed(in.Request.Seat, in.Runs, in.Events))
	}
	plan := PlanContinue(in)
	if plan.Next != NextReviewFix {
		t.Fatalf("next = %q (reason %q), want the review's fix round", plan.Next, plan.Reason)
	}
}

// TestPlanScopeFailThenFixIsInsideTheFix: a scope-only gate fail, a flow fix
// writer, then an outside stop inside the fix: the continue reads the gate fix
// round as used and refuses at the written boundary.
func TestPlanScopeFailThenFixIsInsideTheFix(t *testing.T) {
	in, log := planInputBase(t, TierOneShot)
	in.Request.Seat = "code-writer"
	log.add("test", "scope: fail: outside.go")
	log.checkpoint(t, checkpoint{Stage: "written", SHA: "sha-a", Harness: "fake", Model: "model-a", FixUsed: true})
	in.Events = log.events
	in.Runs = []ledger.Run{fixWriterRun(1, "code-writer", "2026-01-01T00:00:01.500000000Z")}
	if !gateFixUsed(in.Request.Seat, in.Runs, in.Events) {
		t.Fatal("gateFixUsed = false, want the scope fix round counted")
	}
	plan := PlanContinue(in)
	if plan.Reason != "stopped inside the fix stage; continue cannot pick that up yet" {
		t.Fatalf("reason = %q, want the inside-the-fix refusal", plan.Reason)
	}
}

// TestFixRunPicksTheLaterRunInTheSameSecond: two runs that qualify in the
// failure's second pick the one that began later, so the hand-writer reason of
// the review stop names the run that really used the round.
func TestFixRunPicksTheLaterRunInTheSameSecond(t *testing.T) {
	events := []ledger.Event{
		{ID: 1, Time: "2026-01-01T00:00:01Z", Kind: "test", Line: "fail: go test ./..."},
		{ID: 2, Time: "2026-01-01T00:00:01Z", Kind: "verdict", Line: "VERDICT: blocking: parse drops the last byte"},
	}
	runs := []ledger.Run{
		fixWriterRun(1, "code-writer", "2026-01-01T00:00:01.100000000Z"),
		fixHandRun(2, "2026-01-01T00:00:01.900000000Z"),
	}
	fix, ok := reviewFixRun("code-writer", runs, events)
	if !ok || fix.Origin != ledger.OriginHand {
		t.Fatalf("reviewFixRun = %+v ok=%v, want the later hand run of the second", fix, ok)
	}
	fix, ok = gateFixRun("code-writer", runs, events)
	if !ok || fix.Origin != ledger.OriginHand {
		t.Fatalf("gateFixRun = %+v ok=%v, want the later hand run of the second", fix, ok)
	}
}

// TestRefreshOnStopClearsLegacyFixUsed: a checkpoint stored with FixUsed true
// by an older build, with no failure on the task, is refreshed to false at the
// stop; a checkpoint with a real failure behind it stays true.
func TestRefreshOnStopClearsLegacyFixUsed(t *testing.T) {
	e := newEnv(t)
	id, _ := seedStopped(t, e, handReq())
	legacy, err := json.Marshal(checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake", FixUsed: true})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := e.led.AddEvent(id, "checkpoint", string(legacy)); err != nil {
		t.Fatalf("AddEvent checkpoint: %v", err)
	}

	cause := errors.New("outside")
	if err := e.deps.refreshOnStop(id, cause); !errors.Is(err, cause) {
		t.Fatalf("refreshOnStop = %v, want the cause", err)
	}
	cps := checkpoints(t, e.led, id)
	if last := cps[len(cps)-1]; last.FixUsed {
		t.Fatalf("refreshed checkpoint FixUsed = true, want the legacy flag cleared")
	}
	if len(cps) != 2 {
		t.Fatalf("checkpoints = %d, want the refresh appended", len(cps))
	}

	if err := e.led.AddEvent(id, "test", "fail: go test ./..."); err != nil {
		t.Fatalf("AddEvent test: %v", err)
	}
	fixRunID, err := e.led.StartRun(id, "code-writer", "fake", "model-a", "pane-0", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := e.led.EndRun(fixRunID, "done", ""); err != nil {
		t.Fatalf("EndRun: %v", err)
	}
	if err := e.deps.refreshOnStop(id, cause); !errors.Is(err, cause) {
		t.Fatalf("refreshOnStop = %v, want the cause", err)
	}
	cps = checkpoints(t, e.led, id)
	if last := cps[len(cps)-1]; !last.FixUsed {
		t.Fatalf("refreshed checkpoint FixUsed = false, want the real fix round kept")
	}
}

// runOverLandModes runs a fix-round shape with the project's [land] mode left
// unset, set to squash and set to apply: the rounds read the same way.
func runOverLandModes(t *testing.T, name string, run func(t *testing.T, mode string)) {
	t.Helper()
	for _, mode := range []string{"", config.LandSquash, config.LandApply} {
		t.Run(name+" mode "+mode, func(t *testing.T) { run(t, mode) })
	}
}

// seedScopeFixInsideTheFix seeds a stopped one-shot task whose scope-only gate
// failure was answered by a flow fix writer: the gate fix round is used.
func seedScopeFixInsideTheFix(t *testing.T, e env, id string) {
	t.Helper()
	if err := e.led.AddEvent(id, "test", "scope: fail: outside.go"); err != nil {
		t.Fatalf("AddEvent scope fail: %v", err)
	}
	fixRunID, err := e.led.StartRun(id, "code-writer", "fake", "model-a", "pane-0", "")
	if err != nil {
		t.Fatalf("StartRun fix writer: %v", err)
	}
	if err := e.led.EndRun(fixRunID, "done", ""); err != nil {
		t.Fatalf("EndRun fix writer: %v", err)
	}
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake", FixUsed: true})
	addCheckpoint(t, e, id, checkpoint{Stage: "fixed", SHA: "sha-1", Harness: "fake", FixUsed: true})
}

// TestContinueSecondScopeFailureStopsAfterTheFix: a scope-only gate fail, a
// flow fix writer, a passing gate, then a stop outside: the continue re-gates,
// the second scope failure stops the task with today's text, and no second
// fix writer runs.
func TestContinueSecondScopeFailureStopsAfterTheFix(t *testing.T) {
	runOverLandModes(t, "scope regression:", func(t *testing.T, mode string) {
		e := newEnv(t)
		if mode != "" {
			e.project.Land.Mode = mode
		}
		r := handReq()
		r.Scope = []string{"internal/flow/"}
		id, _ := seedStopped(t, e, r)
		if mode == config.LandApply {
			// The gate stops before the land; the start state is only here so
			// an unexpected reach of the ready stage would end ready, not stop.
			if err := writeApplyStart(e.reportDir, "T-1", applySHA("a"), nil); err != nil {
				t.Fatalf("writeApplyStart: %v", err)
			}
		}
		seedScopeFixInsideTheFix(t, e, id)
		fixedBefore := countStage(checkpoints(t, e.led, id), "fixed")
		e.git.changed = func(int) []string { return []string{"outside.go"} }
		e.deps.TestRunner = func(context.Context, string, string) (string, error) { return "ok", nil }

		_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
		if err == nil || !strings.Contains(err.Error(), "out of scope after the fix") {
			t.Fatalf("error = %v, want the second scope failure stop", err)
		}
		wantStatus(t, e.led, id, "stopped")
		if e.herdr.panes != 0 {
			t.Fatalf("panes = %d, want no second fix writer", e.herdr.panes)
		}
		if got := countStage(checkpoints(t, e.led, id), "fixed"); got != fixedBefore {
			t.Fatalf("fixed checkpoints = %d, want no new one", got)
		}
	})
}

// seedT528EndState seeds the ledger at the end of the T-528 sequence: a gate
// fix, a blocking review, a review fix writer, a blocking verification, a hand
// writer and a second blocking review, so both fix rounds are used.
func seedT528EndState(t *testing.T, e env, id string) {
	t.Helper()
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	if err := e.led.AddEvent(id, "test", "fail: go test ./..."); err != nil {
		t.Fatalf("AddEvent test: %v", err)
	}
	fixRunID, err := e.led.StartRun(id, "code-writer", "fake", "model-a", "pane-0", "")
	if err != nil {
		t.Fatalf("StartRun gate fix writer: %v", err)
	}
	if err := e.led.EndRun(fixRunID, "done", ""); err != nil {
		t.Fatalf("EndRun gate fix writer: %v", err)
	}
	addCheckpoint(t, e, id, checkpoint{Stage: "fixed", SHA: "sha-1", Harness: "fake", FixUsed: true})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	firstID := addVerdict(t, e, id, "VERDICT: blocking: parse drops the last byte")
	addCheckpoint(t, e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", ReportID: firstID, Harness: "other", Model: "rev-model"})
	reviewFixID, err := e.led.StartRun(id, "code-writer", "fake", "model-a", "pane-1", "")
	if err != nil {
		t.Fatalf("StartRun review fix writer: %v", err)
	}
	if err := e.led.EndRun(reviewFixID, "done", ""); err != nil {
		t.Fatalf("EndRun review fix writer: %v", err)
	}
	addCheckpoint(t, e, id, checkpoint{Stage: "fixed", SHA: "sha-1", Harness: "fake", FixUsed: true})
	addVerdict(t, e, id, "verify: VERDICT: blocking: the fix broke the build")
	if _, err := e.led.StartHandRun(id, "code-writer", "fake", "hand-model", "hand-pane", ""); err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}
	if err := e.led.EndRun(runs[len(runs)-1].ID, "done", ""); err != nil {
		t.Fatalf("EndRun hand writer: %v", err)
	}
	if err := e.led.AddEvent(id, "dispatch", "hand writer code-writer on fake/hand-model pane hand-pane from sha-b, dirty: none"); err != nil {
		t.Fatalf("AddEvent dispatch: %v", err)
	}
	if err := e.led.AddEvent(id, "dispatch", "hand commit: from sha-b"); err != nil {
		t.Fatalf("AddEvent hand commit: %v", err)
	}
	secondID := addVerdict(t, e, id, "VERDICT: blocking: still drops the last byte")
	addCheckpoint(t, e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", ReportID: secondID, Harness: "other", Model: "rev-model", FixUsed: true})
}

// TestContinueT528EndStateStopsEverywhere: the T-528 sequence ends inside the
// fix, so the continue refuses without any pane and without a landing, under
// every land mode.
func TestContinueT528EndStateStopsEverywhere(t *testing.T) {
	runOverLandModes(t, "T-528:", func(t *testing.T, mode string) {
		e := newEnv(t)
		withOther(&e)
		if mode != "" {
			e.project.Land.Mode = mode
		}
		r := reviewedReq()
		r.Seat = "code-writer"
		id, _ := seedStopped(t, e, r)
		seedT528EndState(t, e, id)

		_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
		if err == nil || !strings.Contains(err.Error(), "stopped inside the fix stage") {
			t.Fatalf("error = %v, want the inside-the-fix refusal", err)
		}
		wantStatus(t, e.led, id, "stopped")
		if e.herdr.panes != 0 {
			t.Fatalf("panes = %d, want no writer", e.herdr.panes)
		}
		if len(e.git.landed) != 0 {
			t.Fatalf("landed = %v, want no landing", e.git.landed)
		}
	})
}

// TestFixRoundReviewFixLandsUnderLandModes: the T-538 shape, run to a landing
// with the project's [land] mode set to squash and to apply, and left unset:
// the review fix round runs and the task lands the same way.
func TestFixRoundReviewFixLandsUnderLandModes(t *testing.T) {
	runOverLandModes(t, "review fix:", func(t *testing.T, mode string) {
		e := newEnv(t)
		withOther(&e)
		if mode != "" {
			e.project.Land.Mode = mode
		}
		if mode == config.LandApply {
			// The apply stage is not built yet (LANDMODE L4a2): the continue
			// runs the same fix rounds and ends ready instead of landing.
			if err := writeApplyStart(e.reportDir, "T-1", applySHA("a"), nil); err != nil {
				t.Fatalf("writeApplyStart: %v", err)
			}
		}
		r := reviewedReq()
		r.Seat = "code-writer"
		id, _ := seedHandWriter(t, e, r)
		e.deps.Git = &dirtyOnceGit{fakeGit: e.git}
		crossSecond(t)
		handReport(t, e, id)
		var n reviewLaunches
		e.herdr.onRun = verifyRoutes(e, e.workerReports("fixed it"), blockVerdict, verifyOK, &n)

		_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
		if mode == config.LandApply {
			if err != nil {
				t.Fatalf("Continue: %v", err)
			}
			wantStatus(t, e.led, id, "ready")
		} else if err != nil {
			t.Fatalf("Continue: %v", err)
		}
		if n.review != 1 || n.verify != 1 {
			t.Fatalf("review launches = %+v, want one review and one verification", n)
		}
		if mode != config.LandApply {
			wantStatus(t, e.led, id, "done")
			if len(e.git.landed) != 1 {
				t.Fatalf("landed = %v, want one landing", e.git.landed)
			}
		} else if len(e.git.landed) != 0 {
			t.Fatalf("landed = %v, want no landing in apply mode", e.git.landed)
		}
	})
}
