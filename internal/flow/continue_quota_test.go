package flow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/report"
)

// errQuotaStop is what a check returns to stop the continue after its one call.
var errQuotaStop = errors.New("no quota for the lane")

// quotaHook records the quota checks a continue makes and answers with err.
type quotaHook struct {
	calls []quotaCall
	err   error
}

// quotaCall is one check: the lane and the stage it named.
type quotaCall struct {
	lane Lane
	next ContinueNext
}

func (h *quotaHook) Check(_ context.Context, lane Lane, next ContinueNext) error {
	h.calls = append(h.calls, quotaCall{lane: lane, next: next})
	return h.err
}

// quotaReq is a request of the given tier: the writer runs on fake/model-a, and
// the reviewed tier's reviewer on other/rev-model.
func quotaReq(tier string) Request {
	r := reviewedReq()
	r.Tier = tier
	r.Seat = "code-writer"
	r.Model = "model-a"
	if tier != TierReviewed {
		r.Reviewer = Lane{}
	}
	return r
}

// quotaWriterStop leaves a stopped task with a done brief round and a done
// writer run, so the continue starts at the writer.
func quotaWriterStop(t *testing.T, e env) string {
	t.Helper()
	id, _ := seedStopped(t, e, quotaReq(TierOneShot))
	addDoneBriefRun(t, e, id)
	runID, err := e.led.StartRun(id, "code-writer", "fake", "model-a", "pane-0", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := e.led.EndRun(runID, "done", ""); err != nil {
		t.Fatalf("EndRun: %v", err)
	}
	return id
}

// quotaWrittenStop leaves a stopped one-shot task after its written checkpoint,
// so the continue starts at the gate.
func quotaWrittenStop(t *testing.T, e env) string {
	t.Helper()
	id, _ := seedStopped(t, e, quotaReq(TierOneShot))
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake", Model: "model-a"})
	return id
}

// quotaTestedOneShot leaves a stopped one-shot task after its tested
// checkpoint, so the continue starts at the land.
func quotaTestedOneShot(t *testing.T, e env) string {
	t.Helper()
	id, _ := seedStopped(t, e, quotaReq(TierOneShot))
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake", Model: "model-a"})
	return id
}

// quotaTestedReviewed leaves a stopped reviewed task after its tested
// checkpoint, so the continue starts at the review.
func quotaTestedReviewed(t *testing.T, e env) string {
	t.Helper()
	id, _ := seedStopped(t, e, quotaReq(TierReviewed))
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake", Model: "model-a"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake", Model: "model-a"})
	return id
}

// quotaBlockedReviewed leaves a stopped reviewed task whose review blocked, so
// the continue starts at the review's fix round.
func quotaBlockedReviewed(t *testing.T, e env) string {
	t.Helper()
	id := quotaTestedReviewed(t, e)
	reportID := addVerdict(t, e, id, blockVerdict)
	addCheckpoint(t, e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", ReportID: reportID, Harness: "other", Model: "rev-model"})
	if err := report.Write(e.reportDir, id, "reviewer", blockVerdict); err != nil {
		t.Fatalf("write findings: %v", err)
	}
	return id
}

// quotaFixedReviewed leaves a stopped reviewed task after its fix, so the
// continue starts at the verification.
func quotaFixedReviewed(t *testing.T, e env) string {
	t.Helper()
	id := quotaBlockedReviewed(t, e)
	addCheckpoint(t, e, id, checkpoint{Stage: "fixed", SHA: "sha-1", Harness: "fake", Model: "model-a", FixUsed: true})
	return id
}

// quotaBriefStop leaves a stopped task whose only run is the brief round, so
// the continue starts at the brief.
func quotaBriefStop(t *testing.T, e env) string {
	t.Helper()
	id, _ := seedStopped(t, e, briefReq())
	addDoneBriefRun(t, e, id)
	return id
}

// TestStartLaneBriefNeverOnReviewer: a brief with no stored brief lane starts
// no lane, even when the request holds a reviewer lane.
func TestStartLaneBriefNeverOnReviewer(t *testing.T) {
	r := briefReq()
	r.BriefReviewer = Lane{}
	r.Reviewer = Lane{Harness: "other", Model: "rev-model"}
	if lane, ok := startLane(r, ContinuePlan{Next: NextBrief}, ContinueOptions{}); ok {
		t.Fatalf("startLane = %+v, want no lane, never the reviewer's", lane)
	}
}

// quotaReviewedBriefStop is quotaBriefStop on the reviewed tier: the reviewer
// flags of a continue name the reviewer, not the brief lane.
func quotaReviewedBriefStop(t *testing.T, e env) string {
	t.Helper()
	r := briefReq()
	r.Tier = TierReviewed
	r.Reviewer = Lane{Harness: "other", Model: "rev-model"}
	id, _ := seedStopped(t, e, r)
	addDoneBriefRun(t, e, id)
	return id
}

// quotaNoLaneStop leaves a stopped task whose request and checkpoint name no
// lane, so the continue starts at the gate with nothing to judge.
func quotaNoLaneStop(t *testing.T, e env) string {
	t.Helper()
	r := quotaReq(TierOneShot)
	r.Harness, r.Model = "", ""
	id, _ := seedStopped(t, e, r)
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1"})
	return id
}

// TestContinueQuotaCheckGetsStartLane: the check runs once, before the claim,
// with the lane the continue starts and its stage. The land and a lane with no
// harness make no call.
func TestContinueQuotaCheckGetsStartLane(t *testing.T) {
	writer := Lane{Harness: "fake", Model: "model-a"}
	checkpointReviewer := Lane{Harness: "other", Model: "rev-model"}
	cases := []struct {
		name string
		seed func(t *testing.T, e env) string
		opts ContinueOptions
		want Lane
		next ContinueNext
	}{
		{name: "writer", seed: quotaWriterStop, want: writer, next: NextWriter},
		{name: "gate", seed: quotaWrittenStop, want: writer, next: NextGate},
		{name: "review fix", seed: quotaBlockedReviewed, want: writer, next: NextReviewFix},
		{name: "review", seed: quotaTestedReviewed, want: Lane{Harness: "other", Model: "rev-model", Effort: "high"}, next: NextReview},
		{name: "review on the flags' lane", seed: quotaTestedReviewed, opts: ContinueOptions{Reviewer: laneOverride}, want: laneOverride, next: NextReview},
		{name: "verify", seed: quotaFixedReviewed, want: checkpointReviewer, next: NextVerify},
		{name: "brief", seed: quotaBriefStop, want: Lane{Harness: "other", Model: "model-b"}, next: NextBrief},
		{name: "brief on the flags' lane", seed: quotaBriefStop, opts: ContinueOptions{Reviewer: laneOverride}, want: laneOverride, next: NextBrief},
		{name: "reviewed brief keeps its lane over the flags", seed: quotaReviewedBriefStop, opts: ContinueOptions{Reviewer: laneOverride}, want: Lane{Harness: "other", Model: "model-b"}, next: NextBrief},
		{name: "land", seed: quotaTestedOneShot, next: NextLand},
		{name: "no harness", seed: quotaNoLaneStop, next: NextGate},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			withOther(&e)
			id := c.seed(t, e)
			hook := &quotaHook{err: errQuotaStop}
			c.opts.QuotaCheck = hook.Check

			_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, c.opts)
			if c.want == (Lane{}) {
				if len(hook.calls) != 0 {
					t.Fatalf("checks = %+v, want none", hook.calls)
				}
				return
			}
			if !errors.Is(err, errQuotaStop) {
				t.Fatalf("ContinueWith error = %v, want the check's error", err)
			}
			if len(hook.calls) != 1 {
				t.Fatalf("checks = %+v, want exactly one", hook.calls)
			}
			if got := hook.calls[0]; got.lane != c.want || got.next != c.next {
				t.Fatalf("check = %+v, want the lane %+v at %q", got, c.want, c.next)
			}
		})
	}
}

// TestContinueQuotaCheckRefusalChangesNothing: a check that refuses returns the
// continue refusal that wraps its error, and claims nothing, records nothing
// and starts nothing.
func TestContinueQuotaCheckRefusalChangesNothing(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id := quotaTestedReviewed(t, e)
	before := mustEvents(t, e, id)
	hook := &quotaHook{err: errors.New("the lane has no quota")}

	_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{QuotaCheck: hook.Check})
	if err == nil {
		t.Fatal("ContinueWith: want the check's refusal")
	}
	if !strings.HasPrefix(err.Error(), continueRefused) {
		t.Fatalf("error = %q, want the continue refusal prefix", err)
	}
	if !errors.Is(err, hook.err) {
		t.Fatalf("error = %v, want it to wrap the check's error", err)
	}
	if len(hook.calls) != 1 {
		t.Fatalf("checks = %d, want one", len(hook.calls))
	}
	if pid, ok, err := e.led.ClientPID(id); err != nil || ok || pid != 0 {
		t.Fatalf("client pid = %d, %v, %v; want the task unclaimed", pid, ok, err)
	}
	if got := mustEvents(t, e, id); len(got) != len(before) {
		t.Fatalf("events = %d, want the %d before the refusal", len(got), len(before))
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 || e.herdr.panes != 0 {
		t.Fatalf("landed = %v, panes = %d; want no launch", e.git.landed, e.herdr.panes)
	}
}

// TestContinueDryRunSkipsQuotaCheck: a dry run makes no check, however the hook
// would answer.
func TestContinueDryRunSkipsQuotaCheck(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id := quotaTestedReviewed(t, e)
	hook := &quotaHook{err: errors.New("a dry run must not check")}

	line, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, true, ContinueOptions{QuotaCheck: hook.Check})
	if err != nil {
		t.Fatalf("ContinueWith dry run: %v", err)
	}
	if len(hook.calls) != 0 {
		t.Fatalf("checks = %+v, want none on a dry run", hook.calls)
	}
	if !strings.Contains(line, "review after the tested checkpoint") {
		t.Fatalf("plan line = %q, want the review plan", line)
	}
}
