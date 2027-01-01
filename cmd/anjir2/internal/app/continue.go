package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// Continue runs a stopped task on from its stage boundary after an outside
// stop; a non-zero lane changes the stored reviewer lane before the first verdict.
func (a *App) Continue(ctx context.Context, repo, id string, dryRun bool, lane flow.Lane, w io.Writer) error {
	p, err := config.Load(repo)
	if err != nil {
		return err
	}
	if err := checkFreeDisk(p); err != nil {
		return err
	}
	if !dryRun {
		if err := a.checkShell(); err != nil {
			return err
		}
		if err := checkGitIdentity(repo); err != nil {
			return err
		}
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	if err := refuseBriefTask(l, id); err != nil {
		return err
	}
	if err := refuseSpecTierTask(l, p, id, "continue refused"); err != nil {
		return err
	}

	// A continue starts a run of its own, with its own fallback notice and its
	// own --quota-ok answer; a dry run changes nothing, so it starts none of
	// them and opens no decision.
	if !dryRun {
		a.beginRun(repo)
	}
	prefix := continueQuotaPrefix(id)
	if a.quotaOK, err = a.checkQuotaOKAs(l, prefix, "continue"); err != nil {
		return err
	}
	// The answer that lets a task stopped by its size go on reads the ledger
	// only: a dry run checks it too and marks nothing.
	sizeID, err := a.checkSizeOK(l, continueSizePrefix(id), "continue", p.SizeOKByArchitect())
	if err != nil {
		return err
	}
	fixOK, err := a.checkFixOK(l, id)
	if err != nil {
		return err
	}
	findings, err := a.checkFindings()
	if err != nil {
		return err
	}
	opts, err := a.continueOptions(ctx, l, p, id, lane)
	if err != nil {
		if dryRun {
			return err
		}
		return a.askUnderAs(repo, l, prefix, err, "continue "+id+" again")
	}
	if sizeID > 0 {
		opts.SizeOK = fmt.Sprintf("D-%d", sizeID)
	}
	opts.FixOK = fixOK
	opts.Findings = findings
	opts.ToBranch = a.opts.ToBranch
	opts.OntoBranch = a.opts.OntoBranch
	if !dryRun {
		opts.QuotaCheck = a.continueQuota(repo, l, p, id)
	}
	hc := a.herdrClient(repo)
	d, err := a.flowDeps(l, repo, p, hc)
	if err != nil {
		return err
	}
	line, err := flow.ContinueWith(ctx, d, repo, p, id, dryRun, opts)
	if !dryRun {
		// Notify only for a continue this process claimed: every refusal returns
		// before the claim, and a lost claim leaves the winner's pid stored. The
		// size answer is marked used on the same test.
		pid := os.Getpid()
		if d.PID != nil {
			pid = d.PID()
		}
		if stored, ok, perr := l.ClientPID(id); perr == nil && ok && stored == pid {
			a.markSizeOK(l, id, sizeID)
			a.notifyResultIn(ctx, hc, l, repo, id)
		}
	}
	if err != nil {
		return err
	}
	if !dryRun {
		a.closeLandedHandPanes(l, repo, id)
		a.closeSuperseded(l, repo, id)
		a.startGoalCheck(l, repo, id)
	}
	fmt.Fprintln(w, line)
	return nil
}

// continueOptions resolves the reviewer lane change of a continue, and refuses
// one that no decision backs or that runs the writer's model, or for the brief
// round the brief author's (briefSkip). On a tier other than reviewed the flags
// name the brief round's lane (flow.applyReviewerLane):
// that lane is filled and model-checked against the brief-reviewer seat, falls
// back in that seat's order, and its alternatives are that seat's order as
// briefSeatLane builds them. A reviewer seat that does not fill the reviewer
// role (a doc reviewer) is filled, falls back and is model-checked in its own
// lanes. The decision check and the Claude home stay the run's reviewer seat's,
// as for a run's one-shot flags (checkRunSeats).
func (a *App) continueOptions(ctx context.Context, l *ledger.Ledger, p config.Project, id string, lane flow.Lane) (flow.ContinueOptions, error) {
	if lane == (flow.Lane{}) {
		return flow.ContinueOptions{}, nil
	}
	decision, err := checkOverrideDecision(l, flow.Request{Reviewer: lane}, a.opts.Decision)
	if err != nil {
		return flow.ContinueOptions{}, err
	}
	stored, err := storedRequest(l, id)
	if err != nil {
		return flow.ContinueOptions{}, err
	}
	reviewerSeat := storedReviewerSeat(p, stored)
	if err := checkOverrideSeat(l, p, decision, reviewerSeat, config.RoleReviewer); err != nil {
		return flow.ContinueOptions{}, err
	}
	home, err := reviewerClaudeHome(l, reviewerSeat)
	if err != nil {
		return flow.ContinueOptions{}, err
	}
	worker := flow.Lane{Harness: stored.Harness, Model: stored.Model, Effort: stored.Effort}
	rseat, _ := p.Seat(reviewerSeat)
	laneSeat, given, fallback := reviewerSeat, lane, allowedLanes(rseat, lanekeys.OtherLanes(p.Roster, worker))
	var candidates []config.Lane
	none := func() error {
		return fmt.Errorf("reviewed tier needs a reviewer: set %q (the old key reviewer.harness still works), pass --reviewer-harness, or add a roster lane that differs from %s",
			"anjir2 set seat."+laneSeat+".harness <name>", laneName(worker))
	}
	skip := skippedLane{lane: worker}
	bseat, brief := p.Seat(briefReviewerSeat)
	brief = brief && lanekeys.FirstSet(stored.Tier, flow.TierOneShot) != flow.TierReviewed
	if brief {
		if skip, err = briefSkip(l, p, worker); err != nil {
			return flow.ContinueOptions{}, err
		}
		laneSeat, fallback = bseat.Name, allowedLanes(bseat, lanekeys.OtherLanes(p.Roster, skip.lane))
	}
	// A seat outside the reviewer role fills, falls back and judges the named
	// lane in its own lanes, as at run (D-2634).
	seatOrder := laneSeat != p.Role(config.RoleReviewer)
	if seatOrder {
		seat, _ := p.Seat(laneSeat)
		sl, err := a.seatCandidates(ctx, l, p, seat, p.Role(config.RoleReviewer), "", lane, nil, &skip.lane, time.Now(), home)
		if err != nil {
			return flow.ContinueOptions{}, err
		}
		given, candidates, fallback, none = withPreset(lane, sl.preset), sl.lanes, sl.lanes, sl.none
	}
	resolved, actor, err := a.fillFrom(seatOrder, func() (flow.Lane, string, error) {
		return a.fillLaneFallback(ctx, l, p, given, laneSeat, "", candidates, fallback, home, none)
	})
	if err != nil {
		return flow.ContinueOptions{}, err
	}
	if lanekeys.SameModel(skip.lane, resolved) {
		if brief {
			return flow.ContinueOptions{}, fmt.Errorf("the brief reviewer must run a different model than %s (%s)", skip.who, skip.label)
		}
		writerSeat := stored.Seat
		if writerSeat == "" {
			writerSeat = p.Role(config.RoleWriter)
		}
		return flow.ContinueOptions{}, fmt.Errorf("%s needs a reviewer on a different model than the writer (%s): set seat.%s.model (and seat.%s.model if it is empty), or %s",
			lanekeys.FirstSet(stored.Tier, flow.TierOneShot), laneName(worker), reviewerSeat, writerSeat, laneCure(p, reviewerSeat, config.RoleReviewer, "with another model"))
	}
	if err := checkSeatModels(p, laneSeat, resolved); err != nil {
		return flow.ContinueOptions{}, err
	}
	if err := checkModelTime(p, resolved, time.Now()); err != nil {
		return flow.ContinueOptions{}, err
	}
	resolved.Actor = actor
	var alts []flow.Lane
	if brief {
		alts = a.briefAlts(ctx, p, fallback, resolved, home)
	} else if alts, err = a.reviewerAlts(ctx, l, p, worker, resolved, reviewerSeat); err != nil {
		return flow.ContinueOptions{}, err
	}
	return flow.ContinueOptions{Reviewer: resolved, ReviewerAlts: alts, Decision: fmt.Sprintf("D-%d", decision), Named: namedLane(lane, resolved)}, nil
}

// storedRequest reads the request a run stored for a task.
func storedRequest(l *ledger.Ledger, id string) (flow.Request, error) {
	encoded, _, ok, err := l.TaskRequest(id)
	if err != nil {
		return flow.Request{}, err
	}
	if !ok {
		return flow.Request{}, fmt.Errorf("continue refused: task %s has no stored request; it was not started by anjir2 run", id)
	}
	var r flow.Request
	if err := json.Unmarshal([]byte(encoded), &r); err != nil {
		return flow.Request{}, fmt.Errorf("continue refused: the stored request of %s is unreadable: %w", id, err)
	}
	return r, nil
}
