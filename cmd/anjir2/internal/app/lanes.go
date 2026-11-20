package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/seatblock"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// writerClaudeHomeKey is the optional ledger setting that names the Claude home
// of the writer seat's pane, for profiles outside ~/.claude*. The flow reads the
// writer's session activity and token usage from it first. Another write seat
// has its own seat.<name>.claude-home, which wins over this one.
func writerClaudeHomeKey(p config.Project) string {
	return "seat." + p.Role(config.RoleWriter) + ".claude-home"
}

// seatKeys are the ledger settings keys that default one seat's lane, in the
// order they are read: the seat key, then the legacy key the seat had before
// seats (worker.* for the writer seat, reviewer.* for the reviewer seat).
type seatKeys struct {
	harness, model, effort, actor []string
}

// keysOf returns the settings keys of a seat. For a writer seat and a tier, the
// model keys start with seat.<name>.model.<tier>, which overrides
// seat.<name>.model for a run of that tier. The reviewer seat and an empty tier
// have no tier key. Only the seats of the writer and reviewer roles have the
// legacy worker.* and reviewer.* keys.
func keysOf(p config.Project, seat, tier string) seatKeys {
	k := seatKeys{
		harness: []string{"seat." + seat + ".harness"},
		model:   []string{"seat." + seat + ".model"},
		effort:  []string{"seat." + seat + ".effort"},
		actor:   []string{"seat." + seat + ".actor"},
	}
	if tier != "" && seat != p.Role(config.RoleReviewer) {
		k.model = append([]string{"seat." + seat + ".model." + tier}, k.model...)
	}
	switch seat {
	case p.Role(config.RoleWriter):
		k.harness = append(k.harness, "worker.harness")
		k.model = append(k.model, "worker.model")
		k.effort = append(k.effort, "worker.effort")
	case p.Role(config.RoleReviewer):
		k.harness = append(k.harness, "reviewer.harness")
		k.model = append(k.model, "reviewer.model")
		k.effort = append(k.effort, "reviewer.effort")
	}
	return k
}

// resolveRequest fills the writer lane, and for the reviewed and spec tiers the
// reviewer lane, from the request, the ledger settings, the project's seat
// overrides and the roster. It also fills the seat profiles that open the
// prompts. A reviewer flag on a run that is neither reviewed nor spec is an
// error, since nothing would use it. It also resolves the actor for each seat
// when configured. For the spec tier it fills the spec phase's own lane and the
// two profiles of its agents. The spec tier needs a reviewer lane before
// anything starts, so a build never fails late after the spec phase. The
// reviewer must run a different model than the writer (see sameModel): a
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
	worker, workerActor, err := a.fillLaneWithActor(ctx, l, p, flow.Lane{Harness: req.Harness, Model: req.Model, Effort: req.Effort}, writer.Name, firstSet(req.Tier, flow.TierOneShot), p.Roster, func() error { return noWorkerHarness(writer.Name) })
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
		spec, err := specLane(l, p, worker)
		if err != nil {
			return req, err
		}
		if err := checkSeatModels(p, specSeat, spec); err != nil {
			return req, err
		}
		if err := checkModelTime(p, spec, now); err != nil {
			return req, err
		}
		req.SpecLane = spec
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
		brief, briefActor, err := a.fillLaneWithActor(ctx, l, p, req.Reviewer, reviewerSeat, "", nil, func() error {
			return fmt.Errorf("reviewed tier needs a reviewer: set %q (the old key reviewer.harness still works), pass --reviewer-harness, or add a roster lane that differs from %s",
				"anjir2 set seat."+reviewerSeat+".harness <name>", laneName(worker))
		})
		if err != nil {
			return req, err
		}
		if sameModel(worker, brief) {
			return req, fmt.Errorf("the brief reviewer must run a different model than the writer (%s)", laneName(worker))
		}
		if err := checkSeatModels(p, reviewerSeat, brief); err != nil {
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
	candidates := otherLanes(p.Roster, worker)
	reviewer, reviewerActor, err := a.fillLaneWithActor(ctx, l, p, req.Reviewer, reviewerSeat, "", candidates, func() error {
		return fmt.Errorf("reviewed tier needs a reviewer: set %q (the old key reviewer.harness still works), pass --reviewer-harness, or add a roster lane that differs from %s",
			"anjir2 set seat."+reviewerSeat+".harness <name>", laneName(worker))
	})
	if err != nil {
		return req, err
	}
	if sameModel(worker, reviewer) {
		return req, fmt.Errorf("%s needs a reviewer on a different model than the writer (%s): set seat.%s.model (and seat.%s.model if it is empty), or add a roster lane with another model",
			req.Tier, laneName(worker), reviewerSeat, writer.Name)
	}
	if err := checkSeatModels(p, reviewerSeat, reviewer); err != nil {
		return req, err
	}
	if err := checkModelTime(p, reviewer, now); err != nil {
		return req, err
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
	keys := []string{writerClaudeHomeKey(p)}
	if seat != p.Role(config.RoleWriter) {
		keys = []string{"seat." + seat + ".claude-home", writerClaudeHomeKey(p)}
	}
	return fromSettings(l, "", keys)
}

// fillLane fills the empty fields of lane, first field by field from the
// seat's ledger settings (for the writer, the settings of the run's tier first), then from the project's override of the seat. When
// the harness is still unknown it takes the first candidate roster lane that
// passes the quota check, and the lane's model and effort fill only the fields
// still empty. With no candidate, none returns the error. A lane whose harness
// and model match a roster lane takes that lane's effort when the effort is
// still empty.
func (a *App) fillLane(ctx context.Context, l *ledger.Ledger, p config.Project, lane flow.Lane, seat, tier string, candidates []config.Lane, none func() error) (flow.Lane, error) {
	var err error
	keys := keysOf(p, seat, tier)
	if lane.Harness, err = fromSettings(l, lane.Harness, keys.harness); err != nil {
		return lane, err
	}
	if lane.Model, err = fromSettings(l, lane.Model, keys.model); err != nil {
		return lane, err
	}
	if lane.Effort, err = fromSettings(l, lane.Effort, keys.effort); err != nil {
		return lane, err
	}
	s, _ := p.Seat(seat)
	lane.Harness = firstSet(lane.Harness, s.Lane.Harness)
	lane.Model = firstSet(lane.Model, s.Lane.Model)
	lane.Effort = firstSet(lane.Effort, s.Lane.Effort)
	if lane.Harness != "" {
		lane.Effort = rosterEffort(p.Roster, lane)
		return lane, nil
	}
	candidates = a.dropOffLanes(p, candidates)
	if len(candidates) == 0 {
		return lane, none()
	}
	picked, err := a.pickLane(ctx, p, candidates)
	if err != nil {
		return lane, err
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
// model was overridden), and an error.
func (a *App) fillLaneWithActor(ctx context.Context, l *ledger.Ledger, p config.Project, lane flow.Lane, seat, tier string, candidates []config.Lane, none func() error) (flow.Lane, string, error) {
	keys := keysOf(p, seat, tier)
	// Read the actor from settings first, then from the seat override
	actorName, err := fromSettings(l, "", keys.actor)
	if err != nil {
		return lane, "", err
	}
	s, hasSeat := p.Seat(seat)
	if actorName == "" && hasSeat && s.Lane.Actor != "" {
		actorName = s.Lane.Actor
	}
	// If no actor, fall back to regular fillLane
	if actorName == "" {
		filled, err := a.fillLane(ctx, l, p, lane, seat, tier, candidates, none)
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
	// (old worker.*/reviewer.* keys are included in settings via keysOf)
	// First, apply settings (seat and legacy keys) to the incoming lane
	var err2 error
	if lane.Harness, err2 = fromSettings(l, lane.Harness, keys.harness); err2 != nil {
		return lane, "", err2
	}
	if lane.Model, err2 = fromSettings(l, lane.Model, keys.model); err2 != nil {
		return lane, "", err2
	}
	if lane.Effort, err2 = fromSettings(l, lane.Effort, keys.effort); err2 != nil {
		return lane, "", err2
	}
	// Apply actor before seat override: actor's model and workstation come next
	actorModel := actor.Model
	actorEffort := actor.Effort
	var actorHarness string
	if lane.Harness == "" {
		if len(actor.Workstations) == 0 {
			return lane, "", fmt.Errorf("actor %q has no workstations", actor.Name)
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
			actorLanes[i] = config.Lane{Harness: w, Model: firstSet(lane.Model, actorModel), Effort: e}
		}
		picked, err := a.pickLane(ctx, p, actorLanes)
		if err != nil {
			return lane, "", fmt.Errorf("actor %q: %w", actor.Name, err)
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
	lane.Harness = firstSet(lane.Harness, s.Lane.Harness)
	lane.Model = firstSet(lane.Model, s.Lane.Model)
	lane.Effort = firstSet(lane.Effort, s.Lane.Effort)
	lane.Effort = rosterEffort(p.Roster, lane)
	// The recorded actor stays configured only when the final model equals the actor's model
	recordedActor := ""
	if lane.Model == actorModel {
		recordedActor = actor.Name
	}
	return flow.Lane{Harness: lane.Harness, Model: lane.Model, Effort: lane.Effort}, recordedActor, nil
}

// fromSettings returns v when set, else the first of the ledger settings keys
// that is set to a non-empty value.
func fromSettings(l *ledger.Ledger, v string, keys []string) (string, error) {
	if v != "" {
		return v, nil
	}
	for _, key := range keys {
		s, ok, err := l.Setting(key)
		if err != nil {
			return "", err
		}
		if ok && s != "" {
			return s, nil
		}
	}
	return "", nil
}

// firstSet returns the first non-empty of the values.
func firstSet(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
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

// pickLane returns the first candidate that passes the project's quota check.
// Each lane the check skips is reported on stderr as "skipped lane: ...".
func (a *App) pickLane(ctx context.Context, p config.Project, lanes []config.Lane) (config.Lane, error) {
	checker := quota.Checker{Cmd: p.QuotaCmd, Threshold: p.QuotaThreshold}
	lane, skipped, err := checker.Pick(ctx, lanes)
	for _, s := range skipped {
		fmt.Fprintf(a.stderr(), "skipped lane: %s\n", s)
	}
	return lane, err
}

// otherLanes are the roster lanes that are reviewer candidates for the worker
// lane, in roster order. A lane is a candidate only when sameModel is false, so
// a lane with the writer's model is never one, even on another harness.
func otherLanes(roster []config.Lane, worker flow.Lane) []config.Lane {
	var out []config.Lane
	for _, l := range roster {
		if !sameModel(worker, flow.Lane{Harness: l.Harness, Model: l.Model, Effort: l.Effort}) {
			out = append(out, l)
		}
	}
	return out
}

// sameModel reports whether the reviewer lane runs the writer's model, so the
// review is not independent. Effort never matters. The truth table:
//
//	both models set          same when the strings are equal, on any harness
//	same harness, one empty  same: an empty model is the harness's default,
//	                         which may be the writer's model
//	harnesses differ, one    not the same: the model is unknowable here, so the
//	empty or both empty      reviewer is allowed
func sameModel(writer, reviewer flow.Lane) bool {
	if writer.Model != "" && reviewer.Model != "" {
		return writer.Model == reviewer.Model
	}
	return writer.Harness == reviewer.Harness
}

// laneName is "harness/model", or just the harness when no model is set.
func laneName(l flow.Lane) string {
	if l.Model == "" {
		return l.Harness
	}
	return l.Harness + "/" + l.Model
}
