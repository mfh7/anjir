package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// outsideFixDispatch opens the dispatch that spends the one fix round after a
// review outside anjir2. It stays distinct from verifyFixDispatch and from
// every other continue dispatch.
const outsideFixDispatch = "continue: at review fix after an outside review"

// DecisionBackedFixRound reports whether answer ("D-n") already backed a fix
// round of the task: the extra round after a blocking verification or the one
// round after an outside review. Both rounds write their answer into their
// dispatch line as " by D-n (".
func DecisionBackedFixRound(events []ledger.Event, answer string) bool {
	if answer == "" {
		return false
	}
	for _, event := range events {
		if event.Kind != "dispatch" {
			continue
		}
		if !strings.HasPrefix(event.Line, verifyFixDispatch) && !strings.HasPrefix(event.Line, outsideFixDispatch) {
			continue
		}
		if strings.Contains(event.Line, " by "+answer+" (") {
			return true
		}
	}
	return false
}

// fixHeld takes one fix round on a held ready task whose review outside
// anjir2 blocked. The outside review is recorded as a blocking reviewed
// checkpoint, then the ordinary review fix and verification do the rest; a
// dry run answers with the plan line and writes nothing. Every refusal comes
// before the claim, and every failure after it goes through the task's fail
// exit.
func (d Deps) fixHeld(ctx context.Context, repo string, p config.Project, task ledger.Task, r Request, worktree string, clientPID int, dryRun bool, opts ContinueOptions) (string, error) {
	id := task.ID
	refuse := func(reason string) (string, error) {
		return id, errors.New(continueRefused + reason)
	}
	if p.Land.Mode == config.LandApply {
		return refuse(fmt.Sprintf("task %s was held with --hold in squash mode, but [land] mode is not squash; set mode = \"squash\" again or close it", id))
	}
	if r.tier() != TierReviewed {
		return refuse(fmt.Sprintf("the task has no reviewer; relaunch it with --supersedes %s", id))
	}
	exists, clean, tip, err := d.continueState(worktree, task.Branch)
	if err != nil {
		return refuse(err.Error())
	}
	if !exists {
		return refuse(fmt.Sprintf("the worktree %s is missing", worktree))
	}
	if !clean {
		return refuse(fmt.Sprintf("the worktree %s is not clean; commit or discard its changes first", worktree))
	}
	events, err := d.Ledger.Events(id)
	if err != nil {
		return refuse(fmt.Sprintf("the events of %s cannot be read: %v", id, err))
	}
	ready, ok := newestHeldReadyEvent(events)
	if !ok {
		return refuse(fmt.Sprintf("task %s has no held-ready event; close it", id))
	}
	if _, landed := heldLandedEvent(events); landed {
		return refuse(fmt.Sprintf("task %s already has a landed record; close it", id))
	}
	_, _, _, _, hasDispatch, err := heldLandingTarget(events, ready.ID)
	if err != nil {
		return refuse(fmt.Sprintf("the landing record of %s is malformed: %v", id, err))
	}
	if hasDispatch {
		return refuse(fmt.Sprintf("task %s already has a landing dispatch; finish the landing with a plain continue", id))
	}
	cp, hasCheckpoint, reason := lastCheckpointOf(events)
	if reason != "" {
		return refuse(reason)
	}
	if hasCheckpoint && cp.SHA != "" && tip != cp.SHA {
		return refuse(fmt.Sprintf("the branch tip %s differs from the last checkpoint's sha %s", tip, cp.SHA))
	}
	reviewed, ok := reviewedCheckpoint(events)
	if !ok {
		return refuse(fmt.Sprintf("task %s has no \"reviewed\" checkpoint; an outside review needs the lane that reviewed", id))
	}
	for _, event := range events {
		if event.Kind == "dispatch" && strings.HasPrefix(event.Line, outsideFixDispatch) {
			return refuse(fmt.Sprintf("the one fix round after an outside review of %s is already used; close it with anjir2 close %s \"<reason>\", or relaunch it with anjir2 run --supersedes %s", id, id, id))
		}
	}
	runs, err := d.Ledger.Runs(id)
	if err != nil {
		return refuse(fmt.Sprintf("the runs of %s cannot be read: %v", id, err))
	}
	used := continueCount(events) - uncountedContinues(events, runs)
	if used >= continueLimit {
		return refuse(fmt.Sprintf("continue is limited to %d; this task already used %d", continueLimit, used))
	}
	if clientPID > 0 && clientPID != d.pid() && d.clientAlive()(clientPID) {
		return refuse("another client took the task")
	}
	line := fmt.Sprintf("continue %s: review fix after an outside review (%d of %d)", id, used+1, continueLimit)
	if dryRun {
		return line, nil
	}
	if opts.QuotaCheck != nil {
		writer := Lane{Harness: r.Harness, Model: r.Model, Effort: r.Effort}
		if writer.Harness != "" {
			if err := opts.QuotaCheck(ctx, writer, NextReviewFix); err != nil {
				return id, fmt.Errorf("%s%w", continueRefused, err)
			}
		}
	}
	base := p.BaseBranch
	if base == "" {
		if base, err = d.Git.CurrentBranch(repo); err != nil {
			return refuse(fmt.Sprintf("find base branch: %v", err))
		}
	}
	claimed, err := d.Ledger.ClaimTask(id, clientPID, d.pid(), task.Status)
	if err != nil {
		return id, fmt.Errorf("%sclaim the task: %w", continueRefused, err)
	}
	if !claimed {
		return id, errors.New(continueRefused + "another client took the task")
	}
	t := &taskState{id: id, repo: repo, base: base, branch: task.Branch, dir: worktree, req: r, p: p, runs: newRunBook(d.Ledger)}
	verdictLine := fmt.Sprintf("VERDICT: blocking: outside review by %s", opts.FixOK)
	reportText := verdictLine + "\n\n" + opts.Findings
	folder := filepath.Join(d.ReportDir, id)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("create the report folder: %v", err), outside(err))
	}
	reportPath := filepath.Join(folder, fmt.Sprintf("%d.reviewer.read", time.Now().UnixNano()))
	if err := os.WriteFile(reportPath, []byte(reportText), 0o644); err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("write the outside review report: %v", err), outside(err))
	}
	if err := d.Ledger.AddEvent(id, "verdict", verdictLine); err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("record the outside review verdict: %v", err), outside(err))
	}
	verdictID, err := d.Ledger.LastEventID(id)
	if err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("read the outside review verdict id: %v", err), outside(err))
	}
	// A crash between the verdict event and this checkpoint leaves the older
	// checkpoint in place, so a plain continue ends the task ready again with
	// the outside round not used.
	reviewedCP := checkpoint{Stage: "reviewed", ReportID: verdictID, Harness: reviewed.Harness, Model: reviewed.Model, Effort: reviewed.Effort}
	if err := d.writeCheckpoint(id, worktree, task.Branch, reviewedCP); err != nil {
		return id, t.fail(ctx, d, err.Error(), outside(err))
	}
	dispatch := fmt.Sprintf("%s by %s (%d of %d)", outsideFixDispatch, opts.FixOK, used+1, continueLimit)
	if err := d.Ledger.AddEvent(id, "dispatch", dispatch); err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("record the outside review fix dispatch: %v", err), outside(err))
	}
	if err := d.Ledger.SetStatus(id, "working"); err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("set status working: %v", err), outside(err))
	}
	plan := ContinuePlan{Next: NextReviewFix, Stage: "reviewed", Verdict: verdictLine, Reviewer: laneOf(reviewed)}
	if err := t.continueFrom(ctx, d, plan, reportText); err != nil {
		return id, err
	}
	return line, nil
}
