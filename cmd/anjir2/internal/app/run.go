package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/architect"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/scopecheck"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/remotetest"
)

// architectFeedInterval is how often the run process feeds the architect pane.
// Tests may shorten this.
var architectFeedInterval = 3 * time.Second

// mergeHeadRefusal is the refusal of a merge request on a checkout whose
// MERGE_HEAD run cannot adopt: several lines, as an octopus merge leaves them,
// or one line that is not a single full object id. gitx.MergeHead answers
// present with an empty sha for both. The user aborts that merge by hand and
// reissues the run with the resolved sha from a clean checkout.
func mergeHeadRefusal(repo, sha string) error {
	return fmt.Errorf("repo %s holds a MERGE_HEAD run cannot adopt (several commits, as an octopus merge leaves, or an unreadable line): run git merge --abort there, then run anjir2 run --merge %s \"<task>\" from a clean checkout", repo, sha)
}

// mergeHeadMismatch is the refusal of a merge request on a checkout that is
// mid-merge on another commit than the requested one. Both shas are named, so
// the user can adopt the merge in progress or abort it and rerun.
func mergeHeadMismatch(repo, head, sha string) error {
	return fmt.Errorf("repo %s is mid-merge on %s, not on the --merge commit %s: run anjir2 run --merge MERGE_HEAD \"<task>\" to adopt that merge, or run git merge --abort there and rerun", repo, head, sha)
}

// adoptGate reports whether run adopts the main checkout's merge in progress
// instead of refusing it. It refuses, in this order, a MERGE_HEAD run cannot
// adopt, a MERGE_HEAD on another commit than the requested one, and a merge
// state with an entry the flow cannot carry; a checkout with no MERGE_HEAD is
// no adopt. The gate only reads: the flow carries the merge into the task
// worktree and aborts it here later, under its own fresh reads of the same
// checkout.
func adoptGate(repo, sha string) (bool, error) {
	head, present, err := gitx.MergeHead(repo)
	if err != nil || !present {
		return false, err
	}
	if head == "" {
		return false, mergeHeadRefusal(repo, sha)
	}
	if head != sha {
		return false, mergeHeadMismatch(repo, head, sha)
	}
	// Only a MERGE_HEAD on the requested sha pays for a status read. The flow
	// reads the lists again after the replay; this read can be stale by then.
	_, _, refused, err := gitx.MergeState(repo)
	if err != nil {
		return false, err
	}
	if len(refused) > 0 {
		return false, flow.AdoptRefusal(repo, sha, refused)
	}
	return true, nil
}

// Run drives one task through its tier. It loads the project config, fills
// the worker lane (and for the reviewed tier the reviewer lane) from the
// request, the ledger settings and the roster, refuses a brief that no
// architect OK names and a dirty repository before anything is recorded, and
// hands everything to flow.Run with the real wiring (gitx for git, herdr over
// the CLI for panes, the loaded harness table, the report inbox under .anjir2,
// the running executable). It returns the task ID, also on handled failures,
// like flow.Run.
func (a *App) Run(ctx context.Context, repo string, req flow.Request) (string, error) {
	a.beginRun(repo)
	p, err := config.Load(repo)
	if err != nil {
		return "", err
	}
	// The spec tier is off unless the project sets spec_tier = true; the
	// refusal names the trigger and runs before any quota, worktree or agent.
	if err := refuseSpecTierRun(p, req); err != nil {
		return "", err
	}
	// A --no-brief-round run is one regular file on the one-shot tier; the
	// refusal runs before any ledger row, quota question or lane is read.
	if err := refuseNoBriefRound(repo, p, req); err != nil {
		return "", err
	}
	// A held task only exists in squash mode.
	if req.Hold && p.Land.Mode == config.LandApply {
		return "", errors.New(flow.HoldInApplyRefusal)
	}
	// A required-tests run needs the section before any lane or pane work.
	if err := flow.CheckRequiredTestsSection(p, req.RequiredTests); err != nil {
		return "", err
	}
	// The disk guard runs before anything is recorded: a refused run leaves no
	// ledger row, no setting and no pane behind.
	if err := checkFreeDisk(p); err != nil {
		return "", err
	}
	if err := a.checkShell(); err != nil {
		return "", err
	}
	// A run commits the writer's changes and, in squash mode, its landing; a
	// brief-only run commits nothing.
	if !req.BriefOnly {
		if err := checkGitIdentity(repo); err != nil {
			return "", err
		}
		// A held run lands later, by its own continue.
		if !req.Hold {
			if err := checkBaseCheckout(repo, p); err != nil {
				return "", err
			}
		}
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return "", err
	}
	defer l.Close()

	// Lane overrides need a recorded decision. req still holds exactly what
	// the command line gave: settings fill the empty lanes later.
	flags := req.Reviewer
	var decision int64
	if !a.opts.SkipOverrideGuard {
		decision, err = checkOverrideDecision(l, req, a.opts.Decision)
		if err != nil {
			return "", err
		}
		if err := checkRunSeats(l, p, req, decision); err != nil {
			return "", err
		}
		l.SetNewTaskDecision(decision)
	}

	// A brief needs the architect's OK naming its sha256 before anything is
	// recorded; a plain task is never checked, and a repository without an
	// architect pane is never refused. This guard is not the lane guard, so
	// the override refusal above still comes first. A brief-only run writes
	// no code: it is the review before that OK (brief check --review).
	if !req.BriefOnly {
		if err := a.checkBriefOK(l, req.Prompt); err != nil {
			return "", err
		}
	}

	// The user's or a delegate's answer, or the architect's where the project
	// allows it, lets this ticket's diff go over the [size] ticket cap; a bad
	// answer starts nothing (D-1031 P5 a).
	if a.sizeOK, err = a.checkSizeOK(l, runSizePrefix(req.Title), "run", p.SizeOKByArchitect()); err != nil {
		return "", err
	}

	// The user's or a delegate's answer to the goal's brief rounds question
	// lets this run start another brief round after two blocked ones; a bad
	// answer starts nothing.
	if a.roundsOK, err = a.checkRoundsOK(l, req.Title); err != nil {
		return "", err
	}

	// A brief over the project's ticket cap is refused here too, before
	// anything is recorded; a plain task is never checked (D-1031 P3 a). The
	// answer above lets an estimate over the cap through; a brief with no size
	// section stays a refusal.
	if briefcheck.IsBrief(req.Prompt) {
		text := []byte(req.Prompt)
		line := briefcheck.SizeLine(text, p.TicketLineCap())
		_, hasSize := briefcheck.SizeEstimate(text)
		if line.Tag == briefcheck.TagFail && (a.sizeOK == 0 || !hasSize) {
			return "", errors.New("run: " + line.Text)
		}
	}

	// The user's own answer to a quota question lets this one run go under its
	// ask line; a bad answer starts nothing (D-391, D-661 U2 a).
	prefix := runQuotaPrefix(req.Title)
	if a.quotaOK, err = a.checkQuotaOK(l, prefix); err != nil {
		return "", err
	}

	// Warn when the brief names an identifier the scope defines and files
	// outside the scope use; the run goes on whatever it prints.
	for _, w := range scopecheck.Warnings(repo, req.Prompt, req.Scope, p) {
		fmt.Fprintf(a.stderr(), "anjir2: %s\n", w)
	}

	hc := a.herdrClient(repo)
	// Remember the manager pane, so the watchdog observer can read its state.
	// A brief-only run may start from another seat's pane (brief check
	// --review), so it leaves the stored manager pane as it is.
	if pane := os.Getenv("HERDR_PANE_ID"); pane != "" && !req.BriefOnly {
		if err := a.adoptManagerPane(ctx, hc, l, repo, pane); err != nil {
			return "", err
		}
	}

	// A merge request is settled before the dirty check. Apply mode commits
	// nothing in the worktree, so it is refused first. A checkout mid-merge on
	// the requested sha is adopted: the flow carries that merge into the task
	// worktree and then aborts it here, so its dirt is wanted and the dirty
	// check is skipped. Any other MERGE_HEAD, or a merge state entry the flow
	// cannot carry, is refused before the dirty list. AdoptMerge comes only from
	// this gate, so a caller's flag never skips the dirty check.
	req.AdoptMerge = false
	if req.MergeSHA != "" {
		if p.Land.Mode == config.LandApply {
			return "", errors.New("run: merge cannot run in apply mode, which commits nothing in the worktree")
		}
		if req.AdoptMerge, err = adoptGate(repo, req.MergeSHA); err != nil {
			return "", err
		}
	}

	// A squash-mode run needs a clean checkout; an apply-mode run starts on the
	// checkout as it is and lets the guard watch the task's own paths.
	if p.Land.Mode != config.LandApply && !req.AdoptMerge {
		dirty, err := dirtyFiles(repo)
		if err != nil {
			return "", err
		}
		if len(dirty) > 0 {
			return "", dirtyError(repo, dirty)
		}
	}
	req, err = a.resolveRequest(ctx, l, p, req)
	if err != nil {
		return "", a.askUnder(repo, l, prefix, err)
	}
	req, err = a.briefLane(ctx, l, p, req)
	if err != nil {
		return "", a.askUnder(repo, l, prefix, err)
	}
	req.LaunchLanes = a.launchLanes
	markNamedReviewer(&req, flags, decision)
	d, err := a.flowDeps(l, repo, p, hc)
	if err != nil {
		return "", err
	}
	a.ensureBoard(ctx, hc, l, repo, d.Exe)
	a.ensureWatchdog(l, repo, d.Exe, d.StallAfter)

	// Start the architect feed goroutine. One logger spans the interval ticks
	// and the final flush, so one error episode is printed once per run.
	feedLog := &architectFeedLog{w: a.stderr()}
	feedDone := make(chan struct{})
	feedCtx, feedCancel := context.WithCancel(ctx)
	go func() {
		defer close(feedDone)
		a.runArchitectFeed(feedCtx, architectSender(repo, hc, l), l, feedLog)
	}()

	if a.quotaOK > 0 {
		_ = l.SetSetting(quotaOKKey(a.quotaOK), "run")
	}
	if a.sizeOK > 0 {
		req.SizeOK = fmt.Sprintf("D-%d", a.sizeOK)
		_ = l.SetSetting(sizeOKKey(a.sizeOK), "run")
	}
	if a.roundsOK > 0 {
		_ = l.SetSetting(roundsOKKey(a.roundsOK), "run")
	}
	id, err := flow.Run(ctx, d, repo, p, req)
	if a.quotaOK > 0 && id != "" {
		_ = l.SetSetting(quotaOKKey(a.quotaOK), id)
	}
	if a.sizeOK > 0 && id != "" {
		_ = l.SetSetting(sizeOKKey(a.sizeOK), id)
	}
	if a.roundsOK > 0 {
		if id != "" {
			_ = l.SetSetting(roundsOKKey(a.roundsOK), id)
		} else {
			_ = l.DeleteSetting(roundsOKKey(a.roundsOK))
		}
	}

	// Stop the feed goroutine and wait for it to finish before the final flush.
	feedCancel()
	<-feedDone

	// Final flush before notifyResultIn, with a detached context.
	flushCtx, flushCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer flushCancel()
	if !a.opts.NoNotify && os.Getenv("HERDR_PANE_ID") != "" {
		_, err := architect.Feed(flushCtx, architectSender(repo, hc, l), l, "run:"+strconv.Itoa(os.Getpid()))
		feedLog.result(err)
	}

	a.notifyResultIn(ctx, hc, l, repo, id)
	if id != "" {
		a.closeSuperseded(l, repo, id)
		a.startGoalCheck(l, repo, id)
	}

	if p.KeepPanes && id != "" {
		fmt.Fprintf(a.stderr(), "anjir2: panes of %s kept open; close them with: anjir2 clean\n", id)
	}
	return id, err
}

// adoptManagerPane stores pane as manager.pane and stacks the architect under
// it, before the board opens, so the board never splits it. A refused store
// prints its one line and stacks nothing; an architect pane that is the stored
// pane itself has nothing to stack.
func (a *App) adoptManagerPane(ctx context.Context, hc *herdr.Owned, l *ledger.Ledger, repo, pane string) error {
	stored, err := a.rememberManagerPane(ctx, hc, l, repo, pane)
	if err == nil && stored && hc.StackPane != "" && hc.StackPane != pane {
		a.stackBelow(ctx, hc, pane, hc.StackPane)
	}
	return err
}

// rememberManagerPane stores pane as manager.pane, so the watchdog and the
// seat readers find the manager. The pane is stored only when it belongs to
// the repository (hc.Owns, the same check every send passes) or its own
// repository shares it as its manager (servedSeat); otherwise the setting
// stays as it was and one line on stderr says why; a ctx done before the store
// stores nothing. stored reports the store; a failed store is an error. A
// stored own pane gets the seat label "manager"; the label is cosmetic, so a
// failed rename is one line on stderr and nothing more.
func (a *App) rememberManagerPane(ctx context.Context, hc *herdr.Owned, l *ledger.Ledger, repo, pane string) (stored bool, err error) {
	err = hc.Owns(ctx, pane)
	var other *herdr.OtherRepoError
	shared := errors.As(err, &other) && servedSeat(ctx, other, managerPaneKey, pane)
	if err != nil && !shared {
		fmt.Fprintf(a.stderr(), "anjir2: manager.pane not stored: %v%s\n", err, refusalHint(ctx, err))
		return false, nil
	}
	if err := ctx.Err(); err != nil {
		fmt.Fprintf(a.stderr(), "anjir2: manager.pane not stored: %v\n", err)
		return false, nil
	}
	if err := l.SetSetting(managerPaneKey, pane); err != nil {
		return false, fmt.Errorf("store manager pane: %w", err)
	}
	if shared {
		return true, nil
	}
	if err := hc.Rename(ctx, pane, "manager"); err != nil {
		fmt.Fprintf(a.stderr(), "anjir2: manager pane not labelled: %v\n", err)
	}
	return true, nil
}

// stackBelow moves architect under manager, so the architect sits under the
// manager in the manager's tab and the workers and the board keep the worker
// column to themselves. Both panes must belong to the repository first, so a
// stack never moves a pane of another repository. The stack has its own bound:
// the caller goes on whatever happens. A failure is one stderr line and
// nothing more; no pane is closed and nothing is retried. A shared seat pane is
// skipped with no line.
func (a *App) stackBelow(ctx context.Context, hc *herdr.Owned, manager, architect string) {
	if manager == "" || architect == "" {
		return
	}
	sctx, cancel := context.WithTimeout(ctx, hc.StackBound())
	defer cancel()
	for _, pane := range []string{manager, architect} {
		if err := hc.Owns(sctx, pane); err != nil {
			if hc.SharedHome(sctx, pane, err) == "" {
				fmt.Fprintf(a.stderr(), "anjir2: architect pane not stacked: %v\n", err)
			}
			return
		}
	}
	id, err := hc.StackBelow(sctx, manager, architect)
	if err != nil {
		fmt.Fprintf(a.stderr(), "anjir2: architect pane not stacked: %v\n", err)
		return
	}
	if id == "" || id == architect {
		return
	}
	// A cross-workspace move gives the pane a new id. Keep it here so the board
	// split of this run uses the pane's real id, then store it.
	hc.StackPane = id
	if hc.StackMoved != nil {
		hc.StackMoved(architect, id)
	}
}

// stackArchitectPane puts the architect pane under the manager pane when the
// ledger remembers the manager. Without a stored manager pane there is nowhere
// to put it, so nothing happens and herdr is not asked: the first anjir2 run
// stacks it.
func (a *App) stackArchitectPane(ctx context.Context, hc *herdr.Owned, l *ledger.Ledger, architect string) {
	manager, ok, err := l.Setting(managerPaneKey)
	if err != nil {
		fmt.Fprintf(a.stderr(), "anjir2: architect pane not stacked: %v\n", err)
		return
	}
	if !ok || manager == "" {
		return
	}
	a.stackBelow(ctx, hc, manager, architect)
}

// flowDeps builds the flow wiring Run and Resume share: the real git adapter,
// the pane client the caller built, the harness table, the report inbox under
// .anjir2, the running executable, the project's timeouts and the stall bound.
// It reads no task: everything a task needs comes from its request and the
// ledger, which is why a resume can use the same wiring.
func (a *App) flowDeps(l *ledger.Ledger, repo string, p config.Project, hc *herdr.Owned) (flow.Deps, error) {
	table, err := a.harnessTable()
	if err != nil {
		return flow.Deps{}, err
	}
	exe, err := os.Executable()
	if err != nil {
		return flow.Deps{}, fmt.Errorf("find executable: %w", err)
	}
	inbox, err := inboxDir(repo)
	if err != nil {
		return flow.Deps{}, err
	}
	stall := time.Duration(p.StallAfterMinutes) * time.Minute
	if a.opts.StallAfter > 0 {
		stall = a.opts.StallAfter
	}
	// ReviewerActivity stays unset: a reviewer that runs a long command writes
	// nothing for its whole run. Its stall rule reads the pane instead
	// (ReviewerIdleStall): idle with no report is a stall, a running command is
	// not. Its provider errors are read from the session file that started with
	// the round.
	return flow.Deps{
		Ledger:     l,
		Git:        flow.Gitx{},
		Herdr:      hc,
		TestRunner: flow.ProjectTestRunner(p),
		TestHosts: func() ([]string, error) {
			value, ok, err := l.Setting(testHostsKey)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, nil
			}
			return splitTestHosts(value), nil
		},
		TestEnv:   p.EnvEntries(),
		RunRemote: remotetest.Run,
		ArchitectNotify: func(ctx context.Context, line string) error {
			pane, ok, err := l.Setting(architectPaneKey)
			if err != nil {
				return err
			}
			if !ok || pane == "" {
				return errors.New("no architect seat")
			}
			ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			return decisionNotifier(a, repo, l).Notify(ctx, pane, line)
		},
		Harnesses:           table,
		ReportDir:           inbox,
		Exe:                 exe,
		Activity:            activitySource(usageLocator(l, p), harnessKind(table)),
		APIError:            apiErrorSource(usageLocator(l, p), harnessKind(table)),
		WriterAPIErrorSince: reviewerAPIErrorInFunc(harnessKind(table)),
		SessionAPIError:     sessionAPIErrorFunc(harnessKind(table)),
		SessionActivity:     sessionActivityFunc(harnessKind(table)),
		OddOutput:           oddOutputSource(l),
		ReviewerAPIError:    apiErrorSinceSource(reviewerLocator(l, p), harnessKind(table)),
		// The reviewer's Claude profile: read per launch, and the home the round's
		// provider-error read searches first.
		ReviewerClaudeHome: reviewerClaudeHomeFunc(l),
		ReviewerAPIErrorIn: reviewerAPIErrorInFunc(harnessKind(table)),
		ReviewerIdleStall:  true,
		StallAfter:         stall,
		WorkerTimeout:      time.Duration(p.WorkerTimeoutMinutes) * time.Minute,
		KeepPanes:          p.KeepPanes,
		Reap:               a.reaper(hc),
		LaneQuota:          a.laneQuota(l, p),
		LaneReturn:         a.laneReturn(l, p),
		StageQuota:         a.stageQuota(repo, l, p),
		FailoverPick:       a.failoverPick(l, p),
	}, nil
}

// architectFeedLog prints feed errors once per error episode. An episode
// starts with a failure after a success (or the first failure) and ends with a
// success; a persistent identical error is printed once, and the same error
// printed again after a success is a new episode.
type architectFeedLog struct {
	w      io.Writer
	last   string
	active bool
}

// result records one feed call's result. A nil error counts as success, so a
// call that found nothing to do ends the episode too.
func (g *architectFeedLog) result(err error) {
	if err == nil {
		g.last = ""
		g.active = false
		return
	}
	msg := err.Error()
	if g.active && msg == g.last {
		return
	}
	g.last = msg
	g.active = true
	fmt.Fprintf(g.w, "anjir2: architect feed: %v\n", err)
}

// runArchitectFeed calls architect.Feed every architectFeedInterval until ctx is done.
// It does nothing when a.opts.NoNotify is set or when HERDR is not available.
// Errors go through log, which prints each error episode once.
func (a *App) runArchitectFeed(ctx context.Context, hc architect.Notifier, l *ledger.Ledger, log *architectFeedLog) {
	if a.opts.NoNotify || os.Getenv("HERDR_PANE_ID") == "" {
		return
	}
	owner := "run:" + strconv.Itoa(os.Getpid())
	ticker := time.NewTicker(architectFeedInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, err := architect.Feed(ctx, hc, l, owner)
			log.result(err)
		}
	}
}
