package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/seatblock"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// resolveRequest fills the writer lane, and for the reviewed and spec tiers the
// reviewer lane, from the request, the ledger settings, the project's seat
// overrides and the roster. It also fills the seat profiles that open the
// prompts. A reviewer flag on a run that is neither reviewed nor spec is an
// error, since nothing would use it. It also resolves the actor for each seat
// when configured. For the spec tier it fills the spec phase's own lane and the
// two profiles of its agents. The spec tier needs a reviewer lane before
// anything starts, so a build never fails late after the spec phase. The
// reviewer must run a different model than the writer (see lanekeys.SameModel): a
// reviewer on the writer's model is refused, whatever gave it.
func (a *App) resolveRequest(ctx context.Context, l *ledger.Ledger, p config.Project, req flow.Request) (flow.Request, error) {
	now := time.Now()
	writer, req, err := pickWriterSeat(p, req)
	if err != nil {
		return req, err
	}
	reviewerSeat := p.ReviewerName(writer)
	req.Reserved = reservedPaths(p, writer.Name)
	if err := checkScopeReserved(req.Scope, writer.Name, req.Reserved); err != nil {
		return req, err
	}
	req.WriterProfile = writer.PromptProfile()
	rules := p.TextRules(writer.Name)
	req.WriterTextRule, req.ReviewerTextRule = rules.Writer, rules.Reviewer
	req.SpecTextRule, req.PlanTextRule = rules.Spec, rules.Plan
	req.ReviewerSeat = reviewerSeat
	req.ReviewerProfile = seatProfile(p, reviewerSeat)
	home, err := writerClaudeHome(l, p, writer.Name)
	if err != nil {
		return req, err
	}
	req.WriterClaudeHome = home
	// Load user rules for all seats
	req.WriterUserRules = seatUserRulesBlock(p, writer.Name)
	req.ReviewerUserRules = seatUserRulesBlock(p, reviewerSeat)
	tier := lanekeys.FirstSet(req.Tier, flow.TierOneShot)
	given := flow.Lane{Harness: req.Harness, Model: req.Model, Effort: req.Effort}
	wl, err := a.seatCandidates(ctx, l, p, writer, p.Role(config.RoleWriter), tier, given, p.Roster, nil, now, home)
	if err != nil {
		return req, err
	}
	noWriter := func() error { return noWorkerHarness(writer.Name) }
	if wl.none != nil {
		noWriter = wl.none
		given = withPreset(given, wl.preset)
	}
	worker, workerActor, err := a.fillFrom(writer.Name != p.Role(config.RoleWriter), func() (flow.Lane, string, error) {
		return a.fillLaneFallback(ctx, l, p, given, writer.Name, tier, wl.lanes, wl.lanes, home, noWriter)
	})
	if err != nil {
		return req, err
	}
	req.Harness, req.Model, req.Effort = worker.Harness, worker.Model, worker.Effort
	req.WriterActor = workerActor
	if err := checkSeatModels(p, writer.Name, worker); err != nil {
		return req, err
	}
	if err := checkModelTime(p, worker, now); err != nil {
		return req, err
	}
	if req.Tier == flow.TierSpec {
		specSeat := p.Role(config.RoleSpec)
		req.SpecProfile = seatProfile(p, specSeat)
		req.PlanProfile = seatProfile(p, p.Role(config.RolePlan))
		spec, specActor, err := a.specSeatLane(ctx, l, p, worker, specSeat)
		if err != nil {
			return req, err
		}
		if err := checkSeatModels(p, specSeat, spec); err != nil {
			return req, err
		}
		if err := checkModelTime(p, spec, now); err != nil {
			return req, err
		}
		req.SpecLane, req.SpecActor = spec, specActor
		req.SpecUserRules = seatUserRulesBlock(p, specSeat)
		req.PlanUserRules = seatUserRulesBlock(p, p.Role(config.RolePlan))
	}
	if req.Tier != flow.TierReviewed && req.Tier != flow.TierSpec {
		if req.Reviewer == (flow.Lane{}) {
			return req, nil
		}
		if a.opts.Decision == "" {
			return req, fmt.Errorf("reviewer flags need the reviewed or spec tier: pass --tier reviewed, --tier spec, or --facts with a reviewed fact; on a one-shot, --decision D-n makes them the brief round's lane only")
		}
		rhome, err := reviewerClaudeHome(l, reviewerSeat)
		if err != nil {
			return req, err
		}
		skip, err := briefSkip(l, p, worker)
		if err != nil {
			return req, err
		}
		// The flags name the brief round's lane: the brief-reviewer seat fills,
		// falls back and judges it (D-2634), never the roster or the reviewer seat.
		bseat, _ := p.Seat(briefReviewerSeat)
		bl, err := a.seatCandidates(ctx, l, p, bseat, p.Role(config.RoleReviewer), "", req.Reviewer, nil, &skip.lane, now, rhome)
		if err != nil {
			return req, err
		}
		none := bl.none
		if none == nil {
			none = func() error { return fmt.Errorf("the brief round's lane needs a harness: pass --reviewer-harness") }
		}
		brief, briefActor, err := a.fillFrom(true, func() (flow.Lane, string, error) {
			return a.fillLaneFallback(ctx, l, p, withPreset(req.Reviewer, bl.preset), briefReviewerSeat, "", bl.lanes, bl.lanes, rhome, none)
		})
		if err != nil {
			return req, err
		}
		if lanekeys.SameModel(skip.lane, brief) {
			return req, fmt.Errorf("the brief reviewer must run a different model than %s (%s)", skip.who, skip.label)
		}
		if err := checkSeatModels(p, briefReviewerSeat, brief); err != nil {
			return req, err
		}
		if err := checkModelTime(p, brief, now); err != nil {
			return req, err
		}
		brief.Actor = briefActor
		req.BriefReviewer = brief
		req.Reviewer = flow.Lane{}
		return req, nil
	}
	rhome, err := reviewerClaudeHome(l, reviewerSeat)
	if err != nil {
		return req, err
	}
	rseat, _ := p.Seat(reviewerSeat)
	a.passedLanes = nil
	rl, err := a.seatCandidates(ctx, l, p, rseat, p.Role(config.RoleReviewer), "", req.Reviewer, lanekeys.OtherLanes(p.Roster, worker), &worker, now, rhome)
	if err != nil {
		return req, err
	}
	rgiven := req.Reviewer
	noReviewer := func() error {
		return fmt.Errorf("reviewed tier needs a reviewer: set %q (the old key reviewer.harness still works), pass --reviewer-harness, or add a roster lane that differs from %s",
			"anjir2 set seat."+reviewerSeat+".harness <name>", laneName(worker))
	}
	if rl.none != nil {
		noReviewer = rl.none
		rgiven = withPreset(rgiven, rl.preset)
	}
	reviewer, reviewerActor, err := a.fillFrom(reviewerSeat != p.Role(config.RoleReviewer), func() (flow.Lane, string, error) {
		return a.fillLaneFallback(ctx, l, p, rgiven, reviewerSeat, "", rl.lanes, rl.lanes, rhome, noReviewer)
	})
	if err != nil {
		return req, err
	}
	if lanekeys.SameModel(worker, reviewer) {
		return req, fmt.Errorf("%s needs a reviewer on a different model than the writer (%s): set seat.%s.model (and seat.%s.model if it is empty), or %s",
			req.Tier, laneName(worker), reviewerSeat, writer.Name, laneCure(p, reviewerSeat, config.RoleReviewer, "with another model"))
	}
	if err := checkSeatModels(p, reviewerSeat, reviewer); err != nil {
		return req, err
	}
	if err := checkModelTime(p, reviewer, now); err != nil {
		return req, err
	}
	if req.Reviewer.Harness == "" && req.Reviewer.Model == "" {
		req.ReviewerBefore = a.reviewerBefore(p, worker, reviewer, reviewerSeat)
	}
	req.Reviewer = reviewer
	req.ReviewerActor = reviewerActor
	if req.ReviewerAlts, err = a.reviewerAlts(ctx, l, p, worker, reviewer, reviewerSeat); err != nil {
		return req, err
	}
	return req, nil
}

// reservedPaths lists the paths of every write seat other than the one that
// runs. The scope gate refuses a change in them: a run in one write seat never
// edits the paths of another, however the run was chosen.
func reservedPaths(p config.Project, running string) []flow.Reserved {
	var out []flow.Reserved
	for _, name := range p.SeatNames() {
		s, _ := p.Seat(name)
		if name != running && s.Does == config.DoesWrite && len(s.Paths) > 0 {
			out = append(out, flow.Reserved{Seat: name, Globs: s.Paths})
		}
	}
	return out
}

// checkScopeReserved refuses a --scope entry that lies inside the paths of
// another write seat. The scope gate would refuse that change at the end of the
// run, so the conflict stops the run before a worktree exists, and the error
// names the entry, the owning seat and the cure. An empty scope is no conflict,
// and neither is a directory entry that only contains reserved paths without
// lying inside a glob (such as "cmd/"): the gate still holds those paths.
func checkScopeReserved(scope []string, running string, reserved []flow.Reserved) error {
	var seats []string // owning seat of each group, in the order the scope names it
	entries := map[string][]string{}
	for _, e := range scope {
		for _, r := range reserved {
			if !config.PathsMatch(r.Globs, []string{e}) {
				continue
			}
			if _, seen := entries[r.Seat]; !seen {
				seats = append(seats, r.Seat)
			}
			entries[r.Seat] = append(entries[r.Seat], e)
			break
		}
	}
	groups := make([]string, 0, len(seats))
	for _, seat := range seats {
		groups = append(groups, fmt.Sprintf("scope: %s belongs to the %s seat; this run is in the %s seat. Drop it from --scope and give that change to a ticket of the %s seat (--seat %s)",
			strings.Join(entries[seat], ", "), seat, running, seat, seat))
	}
	if len(groups) == 0 {
		return nil
	}
	return errors.New(strings.Join(groups, "\n"))
}

// seatProfile is the prompt profile of a seat, empty when the seat is missing.
func seatProfile(p config.Project, seat string) string {
	s, ok := p.Seat(seat)
	if !ok {
		return ""
	}
	return s.PromptProfile()
}

// seatUserRulesBlock returns the merged user and project rules block for a
// seat. A user file that does not parse leaves the user rules out; the project
// rules are still delivered.
func seatUserRulesBlock(p config.Project, seat string) string {
	block, _ := seatblock.SeatRulesBlock(p, seat)
	return block
}

// noWorkerHarness is the error when no writer harness can be found anywhere.
func noWorkerHarness(seat string) error {
	return fmt.Errorf("no worker harness: set one with %q (the old key worker.harness still works), pass a harness in the request, or add a roster lane",
		"anjir2 set seat."+seat+".harness <name>")
}

// writerClaudeHome is the Claude home of the writer's pane: the seat's own
// setting, else the code writer's.
func writerClaudeHome(l *ledger.Ledger, p config.Project, seat string) (string, error) {
	keys := []string{lanekeys.WriterClaudeHomeKey(p)}
	if seat != p.Role(config.RoleWriter) {
		keys = []string{"seat." + seat + ".claude-home", lanekeys.WriterClaudeHomeKey(p)}
	}
	return lanekeys.FromSettings(l, "", keys)
}

// fillLane fills the empty fields of lane, first field by field from the
// seat's ledger settings (for the writer, the settings of the run's tier first), then from the project's override of the seat. When
// the harness is still unknown it takes the first candidate roster lane that
// passes the quota check, and the lane's model and effort fill only the fields
// still empty. With no candidate, none returns the error. A lane whose harness
// and model match a roster lane takes that lane's effort when the effort is
// still empty. A given harness is quota-checked, and a lane with no quota left
// is replaced by a lane from fallback (see givenLane). claudeHome is the Claude
// home the lane's pane runs with, "" for a lane with none.
func (a *App) fillLane(ctx context.Context, l *ledger.Ledger, p config.Project, lane flow.Lane, seat, tier string, candidates, fallback []config.Lane, claudeHome string, none func() error) (flow.Lane, error) {
	var err error
	keys := lanekeys.KeysOf(p, seat, tier)
	if lane.Harness, err = lanekeys.FromSettings(l, lane.Harness, keys.Harness); err != nil {
		return lane, err
	}
	if lane.Model, err = lanekeys.FromSettings(l, lane.Model, keys.Model); err != nil {
		return lane, err
	}
	if lane.Effort, err = lanekeys.FromSettings(l, lane.Effort, keys.Effort); err != nil {
		return lane, err
	}
	s, _ := p.Seat(seat)
	lane.Harness = lanekeys.FirstSet(lane.Harness, s.Lane.Harness)
	lane.Model = lanekeys.FirstSet(lane.Model, s.Lane.Model)
	lane.Effort = lanekeys.FirstSet(lane.Effort, s.Lane.Effort)
	if lane.Harness != "" {
		if err := checkSeatModels(p, seat, lane); err != nil {
			return lane, err
		}
		lane.Effort = rosterEffort(p.Roster, lane)
		picked, fellBack, err := a.givenLane(ctx, l, p, lane, fallback, claudeHome)
		if err != nil {
			return lane, err
		}
		if fellBack {
			return picked, nil
		}
		return lane, nil
	}
	candidates = a.dropOffLanes(p, candidates)
	if len(candidates) == 0 {
		return lane, none()
	}
	picked, err := a.pickLane(ctx, l, p, candidates, claudeHome)
	if err != nil {
		return lane, err
	}
	if lane.Model != "" {
		// The seat's model replaces a candidate's, so a candidate on another model
		// was judged on a quota this seat's lane does not use.
		a.passedLanes = slices.DeleteFunc(a.passedLanes, func(l flow.Lane) bool { return l.Model != lane.Model })
	}
	lane.Harness = picked.Harness
	if lane.Model == "" {
		lane.Model = picked.Model
	}
	if lane.Effort == "" {
		lane.Effort = picked.Effort
	}
	return lane, nil
}

// fillLaneWithActor is like fillLane but also resolves the actor for the seat.
// It returns the filled lane, the actor name (empty when none or when the
// model was overridden), and an error. It has no fallback list: a lane with no
// quota left is reported as such to the caller.
func (a *App) fillLaneWithActor(ctx context.Context, l *ledger.Ledger, p config.Project, lane flow.Lane, seat, tier string, candidates []config.Lane, none func() error) (flow.Lane, string, error) {
	return a.fillLaneFallback(ctx, l, p, lane, seat, tier, candidates, nil, "", none)
}

// fillLaneFallback is fillLaneWithActor with a fallback list: a lane that the
// caller gave (a flag, a ledger setting or the seat file) and that has no quota
// left is replaced by a lane from fallback (see givenLane). A nil fallback list
// means the caller has none. claudeHome is the Claude home the lane's pane runs
// with, "" for a lane with none.
func (a *App) fillLaneFallback(ctx context.Context, l *ledger.Ledger, p config.Project, lane flow.Lane, seat, tier string, candidates, fallback []config.Lane, claudeHome string, none func() error) (flow.Lane, string, error) {
	return a.fillSeatLane(ctx, l, p, lane, seat, tier, candidates, fallback, claudeHome, none, false)
}

// fillSeatLane is fillLaneFallback; seatOnly lets an actor with no workstation
// left fall back in fallback even when seat also fills the writer or reviewer
// role (see actorFallback).
func (a *App) fillSeatLane(ctx context.Context, l *ledger.Ledger, p config.Project, lane flow.Lane, seat, tier string, candidates, fallback []config.Lane, claudeHome string, none func() error, seatOnly bool) (flow.Lane, string, error) {
	keys := lanekeys.KeysOf(p, seat, tier)
	// Read the actor from settings first, then from the seat override
	actorName, err := lanekeys.FromSettings(l, "", keys.Actor)
	if err != nil {
		return lane, "", err
	}
	s, hasSeat := p.Seat(seat)
	if actorName == "" && hasSeat && s.Lane.Actor != "" {
		actorName = s.Lane.Actor
	}
	// If no actor, fall back to regular fillLane
	if actorName == "" {
		filled, err := a.fillLane(ctx, l, p, lane, seat, tier, candidates, fallback, claudeHome, none)
		return filled, "", err
	}
	// Look up the actor
	actor, ok := p.Actor(actorName)
	if !ok {
		return lane, "", fmt.Errorf("seat %q references unknown actor %q", seat, actorName)
	}
	// Validate that the seat exists when an actor is configured
	if !hasSeat {
		return lane, "", fmt.Errorf("unknown seat %q with actor %q: the seats are %s", seat, actorName, strings.Join(p.SeatNames(), ", "))
	}
	// Resolution order per docs/design.md §2: flags > settings > actor > seat override
	// (old worker.*/reviewer.* keys are included in settings via lanekeys.KeysOf)
	// First, apply settings (seat and legacy keys) to the incoming lane
	var err2 error
	if lane.Harness, err2 = lanekeys.FromSettings(l, lane.Harness, keys.Harness); err2 != nil {
		return lane, "", err2
	}
	if lane.Model, err2 = lanekeys.FromSettings(l, lane.Model, keys.Model); err2 != nil {
		return lane, "", err2
	}
	if lane.Effort, err2 = lanekeys.FromSettings(l, lane.Effort, keys.Effort); err2 != nil {
		return lane, "", err2
	}
	// Apply actor before seat override: actor's model and workstation come next
	actorModel := actor.Model
	actorEffort := actor.Effort
	var actorHarness string
	// given records a harness from a flag or a ledger setting: the final lane is
	// quota-checked. A harness from the actor's workstation pick was read when it
	// was picked; one from the seat file is recorded by givenBySeat below.
	given := lane.Harness != ""
	if lane.Harness == "" {
		if len(actor.Workstations) == 0 {
			return lane, "", fmt.Errorf("actor %q has no workstations", actor.Name)
		}
		// Before the workstations are read: a fallback must not replace a named model the seat refuses.
		if lane.Model != "" {
			if err := checkSeatModels(p, seat, flow.Lane{Harness: actor.Workstations[0], Model: lane.Model}); err != nil {
				return lane, "", err
			}
		}
		// Build lanes from actor's workstations for quota check.
		// Effort: use lane.Effort (from settings) if set, else actor effort, else seat effort
		actorLanes := make([]config.Lane, len(actor.Workstations))
		for i, w := range actor.Workstations {
			e := lane.Effort
			if e == "" {
				e = actorEffort
				if e == "" {
					e = s.Lane.Effort
				}
			}
			// The candidate lane carries the model the run will really use:
			// an override from a flag or a seat setting wins over the actor's.
			actorLanes[i] = config.Lane{Harness: w, Model: lanekeys.FirstSet(lane.Model, actorModel), Effort: e}
		}
		picked, err := a.pickLane(ctx, l, p, actorLanes, claudeHome)
		if err != nil {
			seatLane, err := a.actorFallback(ctx, l, p, seat, actorLanes, fallback, claudeHome, err, seatOnly)
			if err != nil {
				return lane, "", fmt.Errorf("actor %q: %w", actor.Name, err)
			}
			return seatLane, "", nil
		}
		actorHarness = picked.Harness
		// If lane.Effort was empty, use the picked effort
		if lane.Effort == "" {
			lane.Effort = picked.Effort
		}
	}
	// Actor values apply when not set by flags or settings
	if lane.Model == "" {
		lane.Model = actorModel
	}
	if lane.Effort == "" {
		lane.Effort = actorEffort
		if lane.Effort == "" {
			lane.Effort = s.Lane.Effort
		}
	}
	if lane.Harness == "" {
		lane.Harness = actorHarness
	}
	// Finally, seat override (file config) fills in any remaining empty fields
	givenBySeat := lane.Harness == "" && s.Lane.Harness != ""
	lane.Harness = lanekeys.FirstSet(lane.Harness, s.Lane.Harness)
	lane.Model = lanekeys.FirstSet(lane.Model, s.Lane.Model)
	lane.Effort = lanekeys.FirstSet(lane.Effort, s.Lane.Effort)
	lane.Effort = rosterEffort(p.Roster, lane)
	// The recorded actor stays configured only when the final model equals the actor's model
	recordedActor := ""
	if lane.Model == actorModel {
		recordedActor = actor.Name
	}
	final := flow.Lane{Harness: lane.Harness, Model: lane.Model, Effort: lane.Effort}
	if given || givenBySeat {
		if err := checkSeatModels(p, seat, final); err != nil {
			return final, "", err
		}
		picked, fellBack, err := a.givenLane(ctx, l, p, final, fallback, claudeHome)
		if err != nil {
			return final, "", err
		}
		if fellBack {
			return picked, "", nil
		}
	}
	return final, recordedActor, nil
}

// dropOffLanes removes the candidates whose model is inside a not_during
// window now, printing one skip line each.
func (a *App) dropOffLanes(p config.Project, candidates []config.Lane) []config.Lane {
	now := time.Now()
	kept := make([]config.Lane, 0, len(candidates))
	for _, c := range candidates {
		if window, ok := p.ModelOff(c.Model, now); ok {
			fmt.Fprintf(a.stderr(), "skipped lane: %s: not during %s\n", laneName(flow.Lane{Harness: c.Harness, Model: c.Model}), window)
			continue
		}
		kept = append(kept, c)
	}
	return kept
}

// pickLane returns the first candidate that is at or above its ask line. Each
// lane the check skips, one whose own login was refused included, is reported
// on stderr as "skipped lane: ...", and a lane whose quota cannot be read is
// reported as a warning and taken. claudeHome is
// the Claude home the lane's pane runs with, "" for a lane with none, and l is
// the ledger the read stores a reset time in (see launchReader): a nil l stores
// nothing.
func (a *App) pickLane(ctx context.Context, l *ledger.Ledger, p config.Project, lanes []config.Lane, claudeHome string) (config.Lane, error) {
	lane, skipped, warnings, err := quota.PickLane(ctx, a.launchReader(l, p, claudeHome), lanes, a.askBelow(p))
	for _, s := range skipped {
		fmt.Fprintf(a.stderr(), "skipped lane: %s\n", s)
	}
	for _, w := range warnings {
		fmt.Fprintf(a.stderr(), "warning: %s\n", w)
	}
	for _, l := range lanes {
		if err == nil && l == lane {
			break
		}
		a.passedLanes = append(a.passedLanes, flow.Lane{Harness: l.Harness, Model: l.Model, Effort: l.Effort, Actor: l.Actor})
	}
	return lane, err
}

// laneName is "harness/model", or just the harness when no model is set.
func laneName(l flow.Lane) string {
	if l.Model == "" {
		return l.Harness
	}
	return l.Harness + "/" + l.Model
}
