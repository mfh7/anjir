package flow

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/remotetest"
	"github.com/mfh7/anjir/v2/internal/report"
)

// TierOneShot is the tier flow implements: one session, one fix attempt.
const TierOneShot = "one-shot"

// tierReason is the tier event line recorded when a one-shot task is created.
const tierReason = "default: one session, requirement clear"

// defaultWorkerTimeout bounds each wait for a worker report; discardGrace
// bounds how long discardReports lingers when it finds nothing to drop.
const (
	defaultWorkerTimeout = 30 * time.Minute
	discardGrace         = time.Millisecond
)

// Deps carries flow's dependencies and tunables. Ledger is the merged ledger
// type; git and herdr sit behind the Git and Herdr interfaces, so tests run
// against fakes or real git temp repos without a live herdr.
type Deps struct {
	Ledger *ledger.Ledger
	// Roles names the seats that fill the roles of a run. Run and Resume set it
	// from the project, so a caller leaves it empty.
	Roles Roles
	// landApply marks an apply-mode run: the checkout may start dirty, the guard
	// watches the task's own paths, and the task goes ready at the land stage.
	landApply bool
	// storeRequest rewrites a task's stored request; nil means
	// d.Ledger.SetTaskRequest. A test replaces it to fail a store.
	storeRequest func(id, requestJSON, worktree string) error
	Git          Git
	Herdr        Herdr
	// ArchitectNotify sends one line to the architect seat; nil means the project
	// has no architect seat.
	ArchitectNotify func(ctx context.Context, line string) error
	Harnesses       map[string]harness.Harness
	// ReportDir is where workers drop their reports and report.Wait reads them.
	ReportDir string
	// Exe is the absolute path of the anjir2 binary; it goes into the worker
	// prompt so the worker can file its report.
	Exe string
	// TestRunner runs the project test command in a directory and returns its
	// output; a non-nil error means the command failed. When nil,
	// ShellTestRunner is used.
	TestRunner func(ctx context.Context, dir, cmd string) (output string, err error)
	// TestHosts reads tests.host at the start of each gate round, at the start
	// of a landing and at the start of an apply: the SSH names of the test
	// machines in order, empty when the setting is off. A failed read runs the
	// round on this computer with no gate-host event and counts as on for the
	// last run before a landing or an apply. Nil means the setting is off.
	TestHosts func() ([]string, error)
	// TestEnv are the project's [env] entries, exported in each remote test.
	TestEnv []string
	// RunRemote runs one gate command on one test machine; nil means
	// remotetest.Run.
	RunRemote func(ctx context.Context, in remotetest.Input) remotetest.Result
	// Now is the clock used to compute wait deadlines; nil means time.Now.
	Now func() time.Time
	// Poll is the report polling interval; non-positive lets report.Wait pick
	// its default.
	Poll time.Duration
	// WorkerTimeout bounds each wait for a worker report; zero means 30
	// minutes.
	WorkerTimeout time.Duration
	// StartTimeout bounds the post-launch wait that confirms the agent is
	// alive; zero means 90 seconds.
	StartTimeout time.Duration
	// Activity reports the newest activity of a harness's agent in dir (the
	// session files it appends to); the stall guard reads it while a writer's
	// report is awaited. Nil turns the guard off for writer waits.
	Activity func(harness, dir string) (time.Time, error)
	// APIError reads the newest message record of a writer's own session and
	// reports whether it is a provider error; the stall guard reacts to it on
	// writer waits (see checkAPIError). Nil, and a harness without a reader,
	// leave the guard as it is.
	APIError func(harness, dir string) (APIRecord, bool, error)
	// WriterAPIErrorSince reads the newest provider error record of the
	// writer's own session that started at or after since, searching home
	// first. A moved writer's wait reads it so an earlier session's record is
	// ignored. Nil leaves a moved writer's wait on APIError.
	WriterAPIErrorSince func(home, harness, dir string, since time.Time) (APIRecord, bool, error)
	// SessionAPIError reads the provider error of the one session a writer was
	// launched with, by its id, searching home first. A fix round reads it: a
	// reviewer has worked in the same worktree by then. Nil means a fix round
	// reads APIError and never moves the writer.
	SessionAPIError func(home, harness, dir, session string) (APIRecord, bool, error)
	// SessionActivity reads the last activity of that session; ok is false when
	// it has no file. It adds to Activity, which may not find the writer's home.
	SessionActivity func(home, harness, dir, session string) (at time.Time, ok bool, err error)
	// ReviewerAPIError reads the newest provider error record of the reviewer's
	// own session, the one that started at or after since; nil turns it off. It
	// searches the round's own environment, the writer's session files included.
	ReviewerAPIError func(harness, dir string, since time.Time) (APIRecord, bool, error)
	// ReviewerClaudeHome is the Claude profile folder of a reviewer seat, read
	// at each reviewer launch, so a setting changed between a run and its
	// continue reaches the next round; empty or nil starts the pane in its own
	// environment.
	ReviewerClaudeHome func(seat string) (string, error)
	// ReviewerAPIErrorIn is ReviewerAPIError for a reviewer started with a seat
	// Claude profile: home is that round's CLAUDE_CONFIG_DIR, searched first.
	ReviewerAPIErrorIn func(home, harness, dir string, since time.Time) (APIRecord, bool, error)
	// OddOutput reads the newest odd-output mark the loop watchdog wrote for the
	// pane under the task (DEGEN1); the guard acts on a mark newer than the first
	// one its wait read. Nil turns the odd check off.
	OddOutput func(task, pane string) (OddMark, bool, error)
	// APIBackoff is how long a transient API error may stay the newest record
	// before the guard prompts the agent; zero means one minute.
	APIBackoff time.Duration
	// ReviewerActivity reports the newest activity of the reviewer's own
	// session. The reviewer works in a temporary copy of the worktree, so the
	// session files keyed by the worktree are the writer's and must never stand
	// in for the reviewer's: without a source that identifies the reviewer's own
	// session, the guard for a reviewer wait is off. Nil (the default) turns it
	// off, which is the safe reading: a reviewer that runs a long command writes
	// nothing for its whole run.
	ReviewerActivity func(harness, dir string) (time.Time, error)
	// ReviewerIdleStall turns on the pane rule of a reviewer wait that has no
	// ReviewerActivity: a reviewer pane that waits for input (herdr idle or
	// done) for StallAfter with no report is interrupted and asked to continue
	// once; the second time ends the round, and a code-review, split-part or
	// brief round moves to the next reviewer lane. A pane that runs a command is
	// working and never counts. False keeps a reviewer's stall rule off, as
	// before.
	ReviewerIdleStall bool
	// LaneQuota is a fresh quota read of one lane of task id: ok is true only
	// when the lane's remaining percent was read and is above zero. Nil means no
	// read: a stored provider block then holds for its TTL.
	LaneQuota func(ctx context.Context, id string, l Lane) (percent int, ok bool)
	// LaneReturn is a fresh quota read of a lane a review round may go back to:
	// ok is true only when the lane has quota left and is not under its ask line.
	// Nil means no return.
	LaneReturn func(ctx context.Context, id string, l Lane) (percent int, ok bool)
	// StageQuota judges a reviewer round's lane before the round starts; an
	// error stops the task outside, before any pane or run. Nil means no check.
	StageQuota func(ctx context.Context, id, stage string, lane Lane) error
	// FailoverPick picks the lane a writer that its provider stopped may move
	// to, from the failover list of the request's writer seat. Nil means no move.
	FailoverPick func(ctx context.Context, r Request, stopped Lane) (Failover, error)
	// KeepPanes leaves the panes of a task that ends (landed or stopped)
	// open, so its sessions stay inspectable; anjir2 clean closes them later.
	// A pane closed for another reason, like the one a start failure replaces,
	// still closes. Default false: every pane closes as before.
	KeepPanes bool
	// Reap stops the processes a task leaves running at its end, at a stop and
	// at a good end alike, and records what the second look found (reap.go);
	// nil reaps nothing.
	Reap Reaper
	// StallAfter is how long an agent may show no activity during a wait for
	// its report before the guard interrupts it; zero means 10 minutes.
	StallAfter time.Duration
	// PID is the pid of the client process that runs the task, recorded so a
	// resume can tell a client that died from one that is still running. Nil
	// means os.Getpid.
	PID func() int
	// ClientAlive reports whether a pid is a live process; a resume refuses a
	// task whose recorded client pid is still alive. Nil means processAlive
	// (signal 0), which on a platform that cannot probe a process reports every
	// pid alive, so a resume is refused rather than launched beside a client.
	ClientAlive func(pid int) bool
	// Scratch creates and removes each task's scratch folder, the TMPDIR of its
	// agents. Nil means the scratch package.
	Scratch ScratchStore
}

// Request is one task's work order, as the user asked for it.
type Request struct {
	Title   string
	Prompt  string
	Harness string
	Model   string
	Effort  string
	// Seat is the writer seat of the run: the seat whose name is the ledger
	// role of the writer runs and whose profile opens the worker prompt. Empty
	// means the code-writer.
	Seat string
	// Reserved are the paths of the other write seats. A changed path inside
	// them fails the scope gate even when Scope covers it. The caller sets it
	// from the seat data; empty means no path is reserved.
	Reserved []Reserved
	// Tier is the tier to run in; empty means one-shot.
	Tier string
	// TierForced is set when the user named the tier (--tier): a seat whose
	// minimum tier is higher refuses it instead of raising it.
	TierForced bool
	// TierReason is the reason recorded on the tier event; empty means the
	// default reason.
	TierReason string
	// Reviewer is the reviewer's lane; the reviewed tier uses it, and the spec
	// tier resolves it up front because its children may be reviewed.
	Reviewer Lane
	// ReviewerAlts are the alternative reviewer lanes, in pick order: the
	// reviewer seat's own lane first, then the roster lanes that fit. The
	// changed-line cap pick at a review round's start takes the first one
	// whose model is under its cap. Empty means no alternative.
	ReviewerAlts []Lane
	// ReviewerBefore are the lanes the launch passed over for their quota before
	// it took Reviewer, in pick order: a later review round goes back to them
	// when they have quota again. Empty for a named reviewer.
	ReviewerBefore []Lane
	// ReviewerOverCap names the decision that keeps the primary reviewer lane
	// whatever its cap (--reviewer-over-cap); empty means no waiver.
	ReviewerOverCap string
	// SizeOK is the decision that lets this ticket's diff go over the [size]
	// ticket cap; empty means none.
	SizeOK string
	// ReviewerNamed is the harness/model of the reviewer lane the command line
	// named with its decision (--reviewer-harness/--reviewer-model on run or
	// continue, when the resolved lane keeps them: no quota fallback); a stored
	// provider block never skips that lane. Empty means none.
	ReviewerNamed string
	// ReviewerNamedBy is the decision (D-n) that named ReviewerNamed.
	ReviewerNamedBy string
	// BriefReviewer is the lane of the brief review; empty means no reviewer on another model.
	BriefReviewer Lane
	// BriefAlts are the brief round's alternative lanes, in pick order: the
	// rest of the brief-reviewer seat's lanes in .anjir2/project.toml. A brief round never
	// takes the reviewer's alternatives. Empty means no alternative.
	BriefAlts []Lane
	// BriefFixed names the stopped task whose brief gaps this run answers.
	BriefFixed string
	// BriefOriginal is the brief text before its one correction; empty means
	// the request holds no corrected brief and the brief round runs as before.
	BriefOriginal string
	// BriefFindings are the findings the correction answered.
	BriefFindings string
	// BriefCorrector is the lane that wrote the correction.
	BriefCorrector Lane
	// BriefFixers are the brief-writer seat's corrector candidate lanes, in
	// pick order. Empty means no correction.
	BriefFixers []Lane
	// BriefFixProfile, BriefFixTextRule and BriefFixUserRules are the
	// brief-writer seat's texts: its profile, its text rule and its user rules.
	BriefFixProfile   string
	BriefFixTextRule  string
	BriefFixUserRules string
	// Supersedes names the stopped task this run replaces (run --supersedes,
	// or the --brief-fixed task). The run records it as its supersedes event.
	// Empty means none.
	Supersedes string
	// BriefOnly ends the task after its brief round: no writer starts, and a
	// round that does not block closes the task (run --brief-only).
	BriefOnly bool
	// NoBriefRound skips the brief round of a one-file change of at most ten
	// lines (run --no-brief-round).
	NoBriefRound bool
	// FixHold holds this ticket's review fix for an architect note (run --fix-hold).
	FixHold bool
	// Hold ends a squash-mode task ready with its work kept (run --hold).
	Hold bool
	// SpecLane is the lane of the spec phase's two agents, the spec-writer and
	// the plan-writer. Empty means the request's own lane. It is never the
	// children's lane: each ticket runs on the request's lane, its reviewer's
	// lane, profiles and actors, like any other task.
	SpecLane Lane
	// WriterProfile is the code-writer seat's profile, which opens the worker
	// prompt. Empty means the prompt opens with the request.
	WriterProfile string
	// ReviewerProfile is the code-reviewer seat's profile, which opens the
	// review and verification prompts. Empty means no profile.
	ReviewerProfile string
	// WriterTextRule, ReviewerTextRule, SpecTextRule and PlanTextRule are the
	// text rules of the writer, reviewer, spec and plan seats, as the project
	// resolves them. A run refuses an empty rule that its prompts use (the
	// writer's always, the reviewer's in the reviewed and spec tiers, the spec
	// and plan rules in the spec tier): see validateRules.
	WriterTextRule   string
	ReviewerTextRule string
	// ReviewerSeat is the seat that reviews this request, as the project
	// resolves it (the writer seat's reviewer key, else the reviewer role).
	// Empty means the seat of the reviewer role.
	ReviewerSeat string
	SpecTextRule string
	PlanTextRule string
	// SpecProfile is the spec-writer seat's profile, which opens the spec
	// phase's spec prompt. Empty means no profile.
	SpecProfile string
	// PlanProfile is the plan-writer seat's profile, which opens the spec
	// phase's plan prompt. Empty means no profile.
	PlanProfile string
	// WriterUserRules, ReviewerUserRules, SpecUserRules and PlanUserRules are the
	// user rules blocks of the writer, reviewer, spec and plan seats. Each block
	// is the rendered text of the rules that apply to that seat. Empty means no
	// rules apply.
	WriterUserRules   string
	ReviewerUserRules string
	SpecUserRules     string
	PlanUserRules     string
	// WriterClaudeHome is the Claude profile folder of the code writer
	// (the setting seat.code-writer.claude-home). When it is not empty and the
	// writer's harness is claude, the writer starts with CLAUDE_CONFIG_DIR set
	// to it. Empty means the pane's own environment.
	WriterClaudeHome string
	// WriterActor is the actor name for the code-writer seat, empty when none
	// is configured or when a flag override changed the model.
	WriterActor string
	// ReviewerActor is the actor name for the code-reviewer seat, empty when
	// none is configured or when a flag override changed the model.
	ReviewerActor string
	// SpecActor is the actor name of the spec seat's lane (SpecLane), which
	// the spec and plan runs record; empty when the lane has no actor.
	SpecActor string
	// Scope is the repository-relative paths the task may change: files, or
	// directories with or without a trailing slash. Empty means no limit.
	Scope []string
	// TestCmd replaces the project's test_cmd for this task. Two independent
	// tasks in one repo (a backend and a frontend) are verified by different
	// commands. Empty means the project's test_cmd.
	TestCmd string
	// ExtraTestCmd is an additional check that runs after TestCmd passed; both
	// must pass. A spec ticket's own test_cmd fills it, so a plan can add a
	// check but never replace, skip or shorten the project's test command.
	// Empty means no extra check.
	ExtraTestCmd string
	// RequiredTests are the test names the ticket requires; each must pass.
	RequiredTests []string
	// MergeSHA is the full hex object id of the commit this task merges into
	// its own worktree; empty means an ordinary request. Part 1 has no CLI
	// flag for it, so only a direct flow caller sets it.
	MergeSHA string
	// MergeBase is the worktree HEAD right after the worktree was added, and
	// the base of the merge's resolution set. The flow fills it; a caller that
	// sets it is refused.
	MergeBase string
	// AdoptMerge is set when the main checkout is mid-merge on MergeSHA (the
	// app gate sets it): the flow then carries that merge into the worktree
	// and aborts it in the main checkout before the writer starts.
	AdoptMerge bool
	// LaunchLanes are the lines of the lanes this launch replaced before the
	// task existed, in pick order; empty means no lane was replaced. Each is a
	// dispatch event line starting "launch lane: ".
	LaunchLanes []string
}

// mergeIdentity is the merge a task carries: the commit it merges and the
// worktree HEAD that merge started from. The zero value is an ordinary task.
type mergeIdentity struct{ sha, base string }

// mergeIdentity returns the request's merge; the zero value for an ordinary
// request.
func (r Request) mergeIdentity() mergeIdentity {
	return mergeIdentity{sha: r.MergeSHA, base: r.MergeBase}
}

// Run drives one task through its tier: create the task, open a worktree on a
// fresh branch, dispatch a worker in a herdr pane, wait for its report, run the
// project test command, and land the work squashed onto the base branch. A
// failing test gets exactly one fix round; a second failure, a worker timeout,
// or a failed land stops the task. The spec tier runs its spec phase in that
// worktree and then its tickets, one after the other, each as a full task of
// its own. Every error after the task is created leaves through the same
// finalization: an escalate event, a stopped task, an ended run, a closed pane
// and a kept worktree, with the original error preserved. It returns the task
// ID, also on handled failures.
func Run(ctx context.Context, d Deps, repo string, p config.Project, r Request) (string, error) {
	d.Roles = rolesOf(p)
	d.landApply = p.Land.Mode == config.LandApply
	p, err := d.prepare(p, r)
	if err != nil {
		return "", err
	}

	id, err := d.Ledger.NewTask(r.Title, r.tier(), "")
	if err != nil {
		return "", fmt.Errorf("create task: %w", err)
	}
	return runTask(ctx, d, repo, p, r, id)
}

// prepare applies the request's test command to the project and rejects a
// Deps, Project or Request that cannot run, before any side effect happens.
// Run and the spec tier's child dispatch both call it, so a child is refused
// before its task row exists.
func (d Deps) prepare(p config.Project, r Request) (config.Project, error) {
	if err := d.validateMerge(p, r); err != nil {
		return p, err
	}
	if strings.TrimSpace(r.TestCmd) != "" {
		p.TestCmd = strings.TrimSpace(r.TestCmd)
	}
	if err := d.validate(p, r); err != nil {
		return p, err
	}
	if _, ok := d.Harnesses[r.Harness]; !ok {
		return p, fmt.Errorf("flow: unknown harness %q", r.Harness)
	}
	return p, nil
}

// validateMerge refuses a merge request the flow cannot run. The caller never
// supplies MergeBase: the flow reads the worktree HEAD and refuses a stored
// value, so no caller can name a base the merge did not start from. Part 1
// runs a merge only on a plain one-shot request, outside apply mode and
// outside the brief-only end, because those tiers have no writer to resolve
// the merge in the worktree.
func (d Deps) validateMerge(p config.Project, r Request) error {
	if r.MergeBase != "" {
		return errors.New("flow: merge base is filled by the flow from the worktree HEAD, not by the caller; leave MergeBase empty")
	}
	if r.AdoptMerge && r.MergeSHA == "" {
		return errors.New("flow: adopt needs a merge sha; AdoptMerge is set only beside MergeSHA")
	}
	if r.MergeSHA == "" {
		return nil
	}
	if !fullHexID(r.MergeSHA) {
		return fmt.Errorf("flow: merge sha %q is not a full hex object id (40 or 64 lowercase hex digits)", r.MergeSHA)
	}
	if tier := r.tier(); tier != TierOneShot {
		return fmt.Errorf("flow: merge runs on the one-shot tier only, not %q", tier)
	}
	if r.BriefOnly {
		return errors.New("flow: merge cannot end with the brief round only: it has no writer to resolve the merge")
	}
	if p.Land.Mode == config.LandApply {
		return errors.New("flow: merge cannot run in apply mode, which commits nothing in the worktree")
	}
	if r.Hold {
		return errors.New("flow: --hold and --merge do not go together")
	}
	return nil
}

// fullHexID reports whether sha is one full hex object id: 40 or 64 lowercase
// ASCII hex digits. An empty string, a short sha, a ref name, an
// option-shaped string and hex digits above 'f' all fail here, before git
// reads the argument.
func fullHexID(sha string) bool {
	if len(sha) != 40 && len(sha) != 64 {
		return false
	}
	for _, c := range sha {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// runTask drives a task whose row already exists: the ordinary path of Run,
// and the path a spec tier's child takes. The spec tier branches off after the
// worktree and the stored request exist, because its phase runs in that
// worktree and its children are tasks of their own.
func runTask(ctx context.Context, d Deps, repo string, p config.Project, r Request, id string) (string, error) {
	// Every error from here on exits through fail; Resume builds the same state
	// from the ledger, so both share every step after the writer's report.
	t := &taskState{
		id:   id,
		repo: repo,
		p:    p,
		req:  r,
		runs: newRunBook(d.Ledger),
	}
	note := t.noter(d)

	if err := noteStart(note, r); err != nil {
		return id, t.fail(ctx, d, err.Error(), err)
	}

	base := p.BaseBranch
	if base == "" {
		var err error
		base, err = d.Git.CurrentBranch(repo)
		if err != nil {
			return id, t.fail(ctx, d, fmt.Sprintf("find base branch: %v", err), outside(err))
		}
	}
	t.base = base
	// An adopt request starts on a mid-merge, dirty main checkout by design.
	if !d.landApply && !r.AdoptMerge {
		clean, err := d.Git.Clean(repo)
		if err != nil {
			return id, t.fail(ctx, d, fmt.Sprintf("check repo: %v", err), outside(err))
		}
		if !clean {
			err := fmt.Errorf("repo %s is not clean; commit or stash before dispatching", repo)
			return id, t.fail(ctx, d, err.Error(), err)
		}
	}

	branch := taskBranch(id, r.Title)
	if err := d.Ledger.SetBranch(id, branch); err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("set task branch: %v", err), outside(err))
	}
	t.branch = branch
	wtDir, err := filepath.Abs(filepath.Join(p.WorktreesDir, id))
	if err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("find the worktree path: %v", err), outside(err))
	}
	if err := d.Git.AddWorktree(repo, wtDir, branch, base); err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("add worktree: %v", err), outside(err))
	}
	t.dir = wtDir
	// An apply-mode run starts the task on the checkout's dirty paths as they
	// are, so the guard needs them later to tell the task's paths from them.
	if d.landApply {
		if err := t.recordApplyStart(d, branch); err != nil {
			return id, t.fail(ctx, d, err.Error(), outside(err))
		}
	}
	// The request, the worktree and the client pid are stored before the agent
	// starts: a client that dies while the panes live leaves a resume what it
	// needs to pick the task up. A merge request reads the worktree HEAD first,
	// so the stored request names the commit the merge started from.
	if r.MergeSHA != "" {
		head, err := d.Git.Head(wtDir, branch)
		if err != nil {
			return id, t.fail(ctx, d, fmt.Sprintf("read the worktree head for merge %s: %v", r.MergeSHA, err), outside(err))
		}
		r.MergeBase, t.req.MergeBase = head, head
	}
	if err := d.recordRequest(id, wtDir, r); err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("store request: %v", err), outside(err))
	}
	// The merge is replayed once, after the request is stored: a crash on
	// either side of this line leaves the ledger the two shas the recovery
	// reads. A conflict is git's nil answer and goes on to the writer; an
	// already-merged commit and any other failure stop the task outside.
	if r.MergeSHA != "" {
		if err := d.Git.MergeInto(wtDir, r.MergeSHA); err != nil {
			return id, t.fail(ctx, d, fmt.Sprintf("merge %s: %v", r.MergeSHA, err), outside(err))
		}
	}
	// An adopt request now carries the main checkout's half-finished merge
	// into the worktree and aborts it in the main checkout before the brief and
	// the writer.
	if r.AdoptMerge {
		if err := t.adoptMainMerge(ctx, d); err != nil {
			return id, err
		}
	}
	// The task's scratch folder is the TMPDIR of every agent it starts. It is
	// created before the first agent, and the flow removes it when the task ends.
	scratchDir, err := d.scratchStore().Create(repo, id)
	if err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("create scratch dir: %v", err), outside(err))
	}
	if err := t.fromBrief(ctx, d, scratchDir, false, ""); err != nil {
		return id, err
	}
	return id, nil
}

// fromBrief runs the brief round and the stages after it; skipBrief keeps a
// recorded verdict from a second brief review, and a non-empty note is
// appended to the writer prompt.
func (t *taskState) fromBrief(ctx context.Context, d Deps, scratchDir string, skipBrief bool, note string) error {
	if !skipBrief {
		if err := briefReview(ctx, d, t); err != nil {
			return err
		}
	}
	if t.req.BriefOnly {
		return t.endBriefOnly(ctx, d)
	}
	// The spec tier runs its phase in this worktree and then its children, each
	// as a task of its own; it never launches a worker of the parent task.
	if t.req.tier() == TierSpec {
		_, err := t.runSpec(ctx, d)
		return err
	}

	if err := t.launchWriter(ctx, d, scratchDir, note); err != nil {
		return err
	}
	_, err := t.finish(ctx, d)
	return err
}

// launchWriter starts the writer session of the task; a merge task reads a
// fresh merge note each time, and an agent that never showed up stops the task.
func (t *taskState) launchWriter(ctx context.Context, d Deps, scratchDir, note string) error {
	prompt := t.req.Prompt
	if note != "" {
		prompt += "\n\n" + note
	}
	// Every newly started writer of a merge task reads what the worktree holds
	// now: a conflict to resolve and conclude, or a merge git already
	// committed.
	if t.req.MergeSHA != "" {
		mergeNote, err := t.mergeNote(d)
		if err != nil {
			return t.fail(ctx, d, err.Error(), outside(err))
		}
		prompt += "\n\n" + mergeNote
	}
	w, err := t.startWriter(ctx, d, workerSession{prompt: workerPromptWithRules(t.req.WriterProfile, t.req.WriterTextRule, t.req.WriterUserRules, prompt, d.agentPrompt(t.id, t.dir), t.req.Scope), scratchDir: scratchDir, label: "worker"})
	if err != nil {
		return err
	}
	if w.exit == nil {
		if err := d.Ledger.SetStatus(t.id, "working"); err != nil {
			return t.fail(ctx, d, fmt.Sprintf("set status working: %v", err), outside(err))
		}
	}
	if exit := w.exit; exit != nil {
		if exit.runReason == "" {
			return t.fail(ctx, d, exit.reason, exit.cause)
		}
		return d.finalize(ctx, t.repo, t.id, t.runs, t.dir, t.pane, exit.reason, exit.runReason, exit.cause)
	}
	return nil
}

// HoldInApplyRefusal refuses --hold in apply mode, where every task ends ready.
const HoldInApplyRefusal = "run: --hold works only in squash mode: in apply mode every task already ends ready and continue applies it uncommitted, not as a commit"

// validate rejects a Deps, Project or Request that cannot run, before any
// side effect happens.
func (d Deps) validate(p config.Project, r Request) error {
	switch {
	case d.Ledger == nil:
		return errors.New("flow: Deps.Ledger is nil")
	case d.Git == nil:
		return errors.New("flow: Deps.Git is nil")
	case d.Herdr == nil:
		return errors.New("flow: Deps.Herdr is nil")
	case len(d.Harnesses) == 0:
		return errors.New("flow: Deps.Harnesses is empty")
	case d.ReportDir == "":
		return errors.New("flow: Deps.ReportDir is empty")
	case d.Exe == "":
		return errors.New("flow: Deps.Exe is empty")
	case p.TestCmd == "":
		return errors.New("flow: project test_cmd is empty")
	case r.Title == "":
		return errors.New("flow: Request.Title is empty")
	case r.Prompt == "":
		return errors.New("flow: Request.Prompt is empty")
	case r.Harness == "":
		return errors.New("flow: Request.Harness is empty")
	}
	if d.landApply && r.Hold {
		return errors.New(HoldInApplyRefusal)
	}
	if err := validateScope(r.Scope); err != nil {
		return err
	}
	if err := validateRulesAndRequired(p, r); err != nil {
		return err
	}
	return d.validateTier(r)
}

// discardReports consumes and drops every pending report for the task and role,
// so a wait that starts afterwards can only be answered by a report filed later.
// It runs before the fix prompt: any report still on disk predates the fix
// and must not answer the fix round. The short deadline with nothing left to
// drop returns nil; a failed read or consume is returned, never read as empty.
func (d Deps) discardReports(ctx context.Context, id, seat string) error {
	role := d.reportRole(seat)
	for {
		// Wait consumes a pending report at once and, with none pending,
		// returns on the short deadline; either way the round is over.
		wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), discardGrace)
		_, err := report.Wait(wctx, d.ReportDir, id, role, d.Poll)
		cancel()
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return nil
			}
			return err
		}
	}
}

// mergeNote is the paragraph a merge task's writer prompt carries: the two
// shas of the merge, the unmerged paths git holds right now, and what
// concludes the merge. A failed read is an error, never a clean answer.
func (t *taskState) mergeNote(d Deps) (string, error) {
	head, present, err := d.Git.MergeHead(t.dir)
	if err != nil {
		return "", fmt.Errorf("read MERGE_HEAD of %s: %w", t.dir, err)
	}
	paths, err := d.Git.UnmergedPaths(t.dir)
	if err != nil {
		return "", fmt.Errorf("read the unmerged paths of %s: %w", t.dir, err)
	}
	return mergeNoteText(t.req.MergeSHA, t.req.MergeBase, t.p.TestCmd, head, present, paths), nil
}

// commitWork commits whatever the worker left in the worktree, so landing never
// depends on the worker remembering to commit. A worker that already committed
// leaves nothing to do. A merge task is refused while its merge is still open:
// a git commit -a would conclude that merge on the writer's behalf.
func (d Deps) commitWork(dir, id string, m mergeIdentity) error {
	if err := d.mergeConcluded(dir, m); err != nil {
		return err
	}
	if _, err := d.Git.CommitAll(dir, "anjir2: worker changes ("+id+")"); err != nil {
		return fmt.Errorf("commit worker changes: %w", err)
	}
	return nil
}

// mergeConcluded refuses to commit a merge task whose merge is still open. A
// held MERGE_HEAD or an unmerged path means the writer has not concluded the
// merge, and either read failure is a stop as well: an unknown state is never
// read as concluded. An ordinary task passes at once.
func (d Deps) mergeConcluded(dir string, m mergeIdentity) error {
	if m.sha == "" {
		return nil
	}
	head, present, err := d.Git.MergeHead(dir)
	if err != nil {
		return outside(fmt.Errorf("read MERGE_HEAD of %s: %w", dir, err))
	}
	if present {
		return outside(fmt.Errorf("merge %s is still open: MERGE_HEAD holds %q; the writer concludes it with git commit in the worktree", m.sha, head))
	}
	paths, err := d.Git.UnmergedPaths(dir)
	if err != nil {
		return outside(fmt.Errorf("read the unmerged paths of %s: %w", dir, err))
	}
	if len(paths) > 0 {
		return outside(fmt.Errorf("merge %s is still open: unmerged paths %s", m.sha, UnmergedPathsText(paths)))
	}
	return nil
}

// runTests runs the project test command in dir and returns its output; a
// non-nil error means the command failed.
func (d Deps) runTests(ctx context.Context, dir, cmd string) (string, error) {
	runner := d.TestRunner
	if runner == nil {
		runner = ShellTestRunner
	}
	out, err := runner(ctx, dir, cmd)
	if err != nil {
		return out, fmt.Errorf("test command %q: %w", cmd, err)
	}
	return out, nil
}

// clock returns d's notion of the current time.
func (d Deps) clock() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// workerTimeout returns the configured bound for each wait for a report.
func (d Deps) workerTimeout() time.Duration {
	if d.WorkerTimeout > 0 {
		return d.WorkerTimeout
	}
	return defaultWorkerTimeout
}
