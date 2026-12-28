package flow

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow/internal/plan"
)

// Limits of a child request built from a ticket.
const (
	// childTitleRunes is the longest child title: the parent id, the ticket id
	// and the ticket title, cut to one line the ledger keeps whole.
	childTitleRunes = 80
	// childSpecBytes is how much of the spec the child prompt carries.
	childSpecBytes = 16 * 1024
	// maxChildTestCmd is the longest ticket test_cmd the gate accepts.
	maxChildTestCmd = 300
)

// specContext is the line that introduces the spec in a child prompt: the
// ticket is the work, the spec is the context a model wrote for it.
const specContext = "Context: the specification written for this build (a model wrote it; follow it where the ticket is silent):"

// runSpec is the spec tier after the parent's worktree and stored request
// exist: the spec phase writes the spec and the plan, then every ticket runs
// as a full task of its own, one after the other, in plan order. A child lands
// on the base branch before the next child starts, so a later child builds on
// an earlier one. An apply child goes ready instead of landing, and a held
// child goes ready with its work kept, so a parent with tickets left stops and
// says why; when the ready or held child was the last ticket, the parent is
// done. A child that stops, or ends in a status other than ready or done,
// stops the parent; the remaining tickets are not started and one event lists
// them. The parent is done only when every child is done or ready, and it has
// no diff of its own.
func (t *taskState) runSpec(ctx context.Context, d Deps) (string, error) {
	note := t.noter(d)
	if err := d.Ledger.SetStatus(t.id, "working"); err != nil {
		return t.id, t.fail(ctx, d, fmt.Sprintf("set status working: %v", err), err)
	}
	res, err := d.specPhase(ctx, specState{
		id:     t.id,
		repo:   t.repo,
		base:   t.base,
		branch: t.branch,
		dir:    t.dir,
		req:    t.req,
		p:      t.p,
		runs:   t.runs,
		note:   note,
		fail: func(ctx context.Context, reason string, cause error) error {
			return t.fail(ctx, d, reason, cause)
		},
	})
	if err != nil {
		return t.id, err
	}
	// The phase removed the parent's worktree and branch: it produces a spec
	// and a plan, not a diff, so the parent keeps no worktree and no diffstat.
	t.dir = ""
	t.branch = ""

	ordered := res.Plan.Order()
	// Every child request is built and put through the ordinary preflight before
	// the first child starts: a ticket the flow cannot run (a bad test_cmd, a
	// reviewed ticket without an independent reviewer) stops the parent with
	// nothing dispatched.
	children := make([]Request, len(ordered))
	projects := make([]config.Project, len(ordered))
	for i, ticket := range ordered {
		child, err := childRequest(t.id, t.req, t.p, res.Spec, ticket)
		if err != nil {
			return t.id, t.fail(ctx, d, err.Error(), err)
		}
		cp, err := d.prepare(t.p, child)
		if err != nil {
			return t.id, t.fail(ctx, d, fmt.Sprintf("ticket %s: %v", ticket.ID, err), err)
		}
		children[i], projects[i] = child, cp
	}

	for i, ticket := range ordered {
		child := children[i]
		// Inbox hygiene: a report left for the parent must not answer a child.
		// The child's own task id is fresh (NewTask below), so its wait can only
		// be answered by a report filed for it.
		d.discardReports(ctx, t.id, d.roles().Writer)
		childID, err := d.Ledger.NewTask(child.Title, child.tier(), "")
		if err != nil {
			return t.id, t.fail(ctx, d, fmt.Sprintf("create the task of ticket %s: %v", ticket.ID, err), err)
		}
		if err := note("dispatch", fmt.Sprintf("child %s -> %s (%s)", ticket.ID, childID, child.tier())); err != nil {
			return t.id, t.fail(ctx, d, err.Error(), err)
		}
		if _, err := runTask(ctx, d, t.repo, projects[i], child, childID); err != nil {
			stop := d.childStopReason(childID, err)
			if err := note("report", fmt.Sprintf("child %s %s stopped: %s", ticket.ID, childID, stop)); err != nil {
				return t.id, t.fail(ctx, d, err.Error(), err)
			}
			reason := fmt.Sprintf("child %s (%s) stopped: %s", ticket.ID, childID, stop)
			if rest := remainingIDs(ordered[i+1:]); rest != "" {
				if err := note("dispatch", "not run: "+rest); err != nil {
					return t.id, t.fail(ctx, d, err.Error(), err)
				}
			}
			return t.id, t.fail(ctx, d, reason, err)
		}
		// An apply child and a held child are not on the base branch, so the
		// next ticket cannot build on either: the parent stops until the child
		// is applied (D-579) or landed.
		childStatus := "done"
		if d.landApply || child.Hold {
			ct, err := d.Ledger.Task(childID)
			if err != nil {
				return t.id, t.fail(ctx, d, fmt.Sprintf("read the status of %s: %v", childID, err), outside(err))
			}
			childStatus = ct.Status
		}
		if err := t.specChildOutcome(ctx, d, ticket, childID, childStatus, child.Hold, remainingIDs(ordered[i+1:])); err != nil {
			return t.id, err
		}
	}

	if err := d.Ledger.SetStatus(t.id, "done"); err != nil {
		return t.id, t.fail(ctx, d, fmt.Sprintf("set status done: %v", err), err)
	}
	p := d.planEnd(ctx, t.repo, t.id, t.dir, "")
	_ = d.reapEnd(ctx, t.id, p)
	d.removeScratch(t.repo, t.id)
	return t.id, nil
}

// specChildOutcome records what became of one spec child and stops the parent
// when the child cannot be built on. A ready child (apply or held) with tickets
// left stops the parent after the not-run line; a ready child that was the last
// ticket lets the parent finish done. A child in any status other than ready
// or done stops the parent in both modes, even when it was the last ticket.
func (t *taskState) specChildOutcome(ctx context.Context, d Deps, ticket plan.Ticket, childID, status string, held bool, rest string) error {
	note := t.noter(d)
	switch status {
	case "ready":
		kind := "ready"
		if held {
			kind = "held"
		}
		if err := note("report", fmt.Sprintf("child %s %s %s", ticket.ID, childID, kind)); err != nil {
			return t.fail(ctx, d, err.Error(), err)
		}
		if rest == "" {
			return nil
		}
		if err := note("dispatch", "not run: "+rest); err != nil {
			return t.fail(ctx, d, err.Error(), err)
		}
		reason := fmt.Sprintf("child %s (%s) is ready to apply; the next ticket builds on it and it is not on %s until it is applied, so the parent stops: apply %s, then run the rest (%s)", ticket.ID, childID, t.base, childID, rest)
		if held {
			reason = fmt.Sprintf("child %s (%s) is held; the next ticket builds on it and it is not on %s until it is landed, so the parent stops: land %s with anjir2 continue %s, then run the rest (%s)", ticket.ID, childID, t.base, childID, childID, rest)
		}
		return t.fail(ctx, d, reason, nil)
	case "done":
		if err := note("report", fmt.Sprintf("child %s %s done", ticket.ID, childID)); err != nil {
			return t.fail(ctx, d, err.Error(), err)
		}
		return nil
	default:
		if err := note("report", fmt.Sprintf("child %s %s stopped: status %s", ticket.ID, childID, status)); err != nil {
			return t.fail(ctx, d, err.Error(), err)
		}
		reason := fmt.Sprintf("child %s (%s) is %s, not ready or done, so the parent stops", ticket.ID, childID, status)
		if rest != "" {
			if err := note("dispatch", "not run: "+rest); err != nil {
				return t.fail(ctx, d, err.Error(), err)
			}
			reason += "; not run: " + rest
		}
		return t.fail(ctx, d, reason, nil)
	}
}

// childRequest builds the request of one ticket: the ticket's work, the spec
// as context, the ticket's tier and scope, and the parent's lanes, profiles,
// actors and hold. The test command is the request's (or the project's), never
// the ticket's: the ticket's own test_cmd is an extra check the gate runs after
// it.
func childRequest(parentID string, parent Request, p config.Project, spec string, ticket plan.Ticket) (Request, error) {
	tier, err := childTier(ticket)
	if err != nil {
		return Request{}, err
	}
	extra, err := ticketTestCmd(ticket)
	if err != nil {
		return Request{}, err
	}
	scope := ticket.Scope
	if len(scope) == 0 {
		scope = parent.Scope
	}
	return Request{
		Title:             cutRunes(fmt.Sprintf("[%s/%s] %s", parentID, ticket.ID, ticket.Title), childTitleRunes),
		Prompt:            ticket.Prompt + "\n\n" + specContext + "\n" + cutBytes(spec, childSpecBytes),
		Harness:           parent.Harness,
		Model:             parent.Model,
		Effort:            parent.Effort,
		Tier:              tier,
		Reviewer:          parent.Reviewer,
		ReviewerAlts:      parent.ReviewerAlts,
		ReviewerBefore:    parent.ReviewerBefore,
		ReviewerOverCap:   parent.ReviewerOverCap,
		BriefReviewer:     parent.BriefReviewer,
		BriefAlts:         parent.BriefAlts,
		WriterProfile:     parent.WriterProfile,
		ReviewerProfile:   parent.ReviewerProfile,
		WriterTextRule:    parent.WriterTextRule,
		ReviewerTextRule:  parent.ReviewerTextRule,
		ReviewerSeat:      parent.ReviewerSeat,
		SpecTextRule:      parent.SpecTextRule,
		PlanTextRule:      parent.PlanTextRule,
		SpecProfile:       parent.SpecProfile,
		PlanProfile:       parent.PlanProfile,
		WriterUserRules:   parent.WriterUserRules,
		ReviewerUserRules: parent.ReviewerUserRules,
		SpecUserRules:     parent.SpecUserRules,
		PlanUserRules:     parent.PlanUserRules,
		WriterActor:       parent.WriterActor,
		ReviewerActor:     parent.ReviewerActor,
		Scope:             scope,
		Reserved:          parent.Reserved,
		Hold:              parent.Hold,
		TestCmd:           p.TestCmd,
		ExtraTestCmd:      extra,
	}, nil
}

// childTier is the tier a ticket runs in. The plan already refuses a spec
// ticket; the flow refuses it again, as a defence, before any child starts.
func childTier(ticket plan.Ticket) (string, error) {
	switch ticket.Tier {
	case "":
		return TierOneShot, nil
	case TierOneShot, TierReviewed:
		return ticket.Tier, nil
	case TierSpec:
		return "", fmt.Errorf("ticket %s: tier: the spec tier cannot nest", ticket.ID)
	}
	return "", fmt.Errorf("ticket %s: tier: %q is not a valid tier", ticket.ID, ticket.Tier)
}

// ticketTestCmd validates the ticket's own test command again, even though the
// plan did: at most 300 characters, one line, not empty after trimming. Empty
// means the ticket adds no check.
func ticketTestCmd(ticket plan.Ticket) (string, error) {
	if ticket.TestCmd == "" {
		return "", nil
	}
	cmd := strings.TrimSpace(ticket.TestCmd)
	if cmd == "" {
		return "", fmt.Errorf("ticket %s: test_cmd: must not be empty after trimming", ticket.ID)
	}
	if n := utf8.RuneCountInString(cmd); n > maxChildTestCmd {
		return "", fmt.Errorf("ticket %s: test_cmd: at most %d characters, got %d", ticket.ID, maxChildTestCmd, n)
	}
	if strings.ContainsAny(cmd, "\r\n") {
		return "", fmt.Errorf("ticket %s: test_cmd: must not contain a line break", ticket.ID)
	}
	return cmd, nil
}

// childReason is the first line of a stopped child's error: every task error
// starts with its cause, and the rest is finalization detail the child's own
// ledger rows already hold.
func childReason(err error) string {
	line, _, _ := strings.Cut(err.Error(), "\n")
	return line
}

// childStopReason is the reason a child stopped with: the escalate reason its
// finalizer recorded, without the worktree note the finalizer adds. A missing
// event falls back to the child's error.
func (d Deps) childStopReason(id string, err error) string {
	line, ok, lerr := d.Ledger.LastEvent(id, "escalate")
	if lerr != nil || !ok {
		return childReason(err)
	}
	reason, _, _ := strings.Cut(line, "; worktree kept at ")
	return reason
}

// remainingIDs lists the ids of the tickets that were not started, in plan
// order, for the "not run" event.
func remainingIDs(tickets []plan.Ticket) string {
	ids := make([]string, len(tickets))
	for i, t := range tickets {
		ids[i] = t.ID
	}
	return strings.Join(ids, ", ")
}

// cutRunes cuts s to at most n runes.
func cutRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// cutBytes cuts s to at most n bytes without splitting a rune.
func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
