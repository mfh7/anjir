package watchdog

import (
	"time"

	"github.com/mfh7/anjir/v2/internal/decide"
	"github.com/mfh7/anjir/v2/internal/report"
)

// Run is one agent run the watchdog monitors.
type Run struct {
	// RunID is the ledger id of the run. The loop keys its checkpoint memory by
	// it, so two runs that reuse a pane never share a checkpoint timer.
	RunID int64
	Task  string
	Pane  string
	Role  string
	// Writer is set when the run fills a writer seat: the seat of the writer
	// role or the writer seat its task's request names.
	Writer     bool
	Launched   bool
	HasAgent   bool
	Status     string // "working", "blocked", "idle", "done", "unknown"
	LastOutput time.Time
	// StartedAt is when the run started; zero means unknown. Row a acts only
	// after the start window below, so a run herdr has not yet shown its agent
	// for is not relaunched, and an unknown start gets no relaunch at all.
	StartedAt time.Time
	// LastNudge is when the newest nudge of this run was recorded; zero means
	// none or an unknown time, and row c then measures the silence from
	// LastOutput instead, as it did before the nudge time existed.
	LastNudge      time.Time
	ReportFiled    bool
	ReviewerActive bool
	// ProviderError is the one-line label of a current non-transient provider
	// error of the run's own agent session, set by the observer for an idle or
	// done run without a report (GitHub #60). Such a pane waits on its
	// provider, not on anjir2: it gets no nudge and no resume, and one
	// escalate that names the error. Empty means no current provider error was
	// read, which is also the answer for a transient error (its nudge and
	// resume paths stay as they were), an unsupported harness and a failed
	// read.
	ProviderError string
	Dialog        *decide.Question
	Counts        Counts
	// HistoryUnavailable reports that the run's watchdog event history could
	// not be read, so its action counts are unknown. Such a run gets exactly
	// one escalate and no action limited by a count.
	HistoryUnavailable bool
	// SourceError reports that a source describing the run (pane state or
	// tail) failed, so its status is unknown for that reason. Such a run gets
	// no action. A pane the source reported cleanly as missing is not a source
	// error.
	SourceError bool
}

// startGrace is how long a launched run may go without an agent before row a
// acts. It equals the flow's start window (defaultStartTimeout in
// internal/flow/start.go): the flow already waits this long for the agent to
// show up after a launch, so row a must not overrule that window.
const startGrace = 90 * time.Second

// Counts tracks action counts for a run.
type Counts struct {
	Relaunches    int
	Nudges        int
	Resumes       int
	ModelSwitches int
}

// Input is the input to Evaluate.
type Input struct {
	Now         time.Time
	StallAfter  time.Duration // zero or invalid means 10 minutes
	Runs        []Run
	ManagerIdle bool
	OpenTasks   int
	// ManagerNudges is the number of manager nudges written since the start
	// of the current idle episode, not for the life of the project.
	ManagerNudges int
	// ManagerIdleSince is when the current idle episode started; zero means
	// the manager is not idle or its start is unknown.
	ManagerIdleSince time.Time
	// LastRunLive is the last tick at which a run was live; zero means unknown.
	// Row (f) with open tasks measures idleness from the later of this instant
	// and ManagerIdleSince, so the gap between two runs of one flow (the writer
	// ends, the acceptance test runs, the reviewer starts) is not idle time.
	LastRunLive time.Time
	// NewestFinished is the id of the newest task whose status is done, closed
	// or stopped; empty when there is none. Row (f) with no open task nudges
	// once per such task.
	NewestFinished string
	// NewestStatus and NewestReason are the status ("done", "closed",
	// "stopped") and the cut stop or close reason of NewestFinished.
	NewestStatus, NewestReason string
	// Stopped lists the tasks stopped now, newest first, at most three; the
	// all-idle nudge names them.
	Stopped []StoppedTask
	// Ready lists the tasks that wait ready to apply, lowest number first, at
	// most three; the idle nudges name them.
	Ready []string
	// Held lists the tasks that wait as held for continue, lowest number first,
	// at most three; the idle nudges name them.
	Held []string
	// NudgedAfter is the finished task id the manager was last nudged after
	// (the ledger setting manager.nudged-after); empty when unset.
	NudgedAfter string
	// IdlePeriod is the start of an all-idle period (no open task, every seat
	// pane idle, no seat waiting for a background job) that has lasted two ticks
	// and has not been nudged yet; zero when there is none. The observer sets it.
	IdlePeriod time.Time
	// IdleStart is the start of the current all-idle period from its first tick,
	// not yet nudged; zero when there is none. A finished-task nudge marks it.
	IdleStart time.Time
	// UnreasonedIdle is the start of an idle period of the manager with an open
	// task and no recorded reason, due for its one nudge; zero when none.
	UnreasonedIdle time.Time
	// ManagerBackground reports that the manager screen shows background work
	// (D-14). Row (f) with no open task then waits the full stall bound, not
	// managerFinishedWait. The observer sets it; false when unknown.
	ManagerBackground bool
	// DecisionOpen reports that a decision waits for the user or that the
	// manager recorded a wait until a later time (anjir2 wait --until); it holds
	// every manager nudge except the one per finished task, which only
	// WaitMarked holds (GitHub issue #18).
	DecisionOpen bool
	// WaitMarked reports that the manager recorded a wait until a later time
	// (anjir2 wait --until), with or without an open decision; it holds the
	// once-per-finished-task nudge of row (f).
	WaitMarked bool
	// ManagerWakeAfter is the per-repo idle threshold after which STOPWAKE wakes
	// an idle manager with an active ticket and no TERHALANG report (GitHub #61
	// stage 2). Zero means the row is off, so every pre-existing Input keeps its
	// exact behaviour.
	ManagerWakeAfter time.Duration
	// ManagerWakeRetries is how many wake attempts one idle episode may get
	// (manager_wake_retries; 0 is legal: never type the line, the exhausted
	// escalate stands).
	ManagerWakeRetries int
	// ManagerWakes is the number of wake attempts ACCEPTED in this idle episode
	// (a Prompt error spends no attempt; an accepted one does).
	ManagerWakes int
	// ManagerLastWake is when the last wake-related row was written, accepted
	// or failed: the retry spacing clock, so repeated Prompt failures wake at
	// most once per ManagerWakeAfter, never per tick.
	ManagerLastWake time.Time
	// ManagerBlocked reports that a TERHALANG block is readable in the manager
	// pane's tail THIS tick. It holds the wake row and the two open-task
	// manager rows; the no-open-task branch and the run rows are not held.
	ManagerBlocked bool
	// ManagerAPIError reports that the seat setting seat.<manager seat>.
	// api-error is non-empty (the #60 seat data): a manager waiting on its
	// provider is not idle-without-cause and is not woken.
	ManagerAPIError bool
	// ManagerWakePeriod is the idle episode start the wake facts were dated
	// from. It must equal managerIdleStart, else the facts come from another
	// episode and the rule stays silent.
	ManagerWakePeriod time.Time
	// ActiveTasks is open+working+review+ready: the manager.md state-1
	// vocabulary of an active ticket. OpenTasks (open/working/review) does not
	// count ready; the wake rule does.
	ActiveTasks int
	// BlockedGoal is the active goal in the blocked state as "G-1: <target>",
	// with the target on one line and cut to 120 runes; empty when there is no
	// blocked goal. The idle nudges append one question about it.
	BlockedGoal   string
	RosterLeft    func(task string) bool
	UserQuestions []UserQuestion
	Rules         []Rule
}

// UserQuestion is a question to the user.
type UserQuestion struct {
	ID   string
	Text string
}

// Rule is a recorded rule that answers a user question.
type Rule struct {
	Name     string
	Contains string
	Answer   string
}

// Action is an action the watchdog recommends.
type Action struct {
	Kind string // "none", "relaunch", "nudge", "resume", "switch-model", "decide", "answer", "escalate", "wake", "stopwake-escalate"
	// RunID is the ledger id of the run the action belongs to. Evaluate fills it
	// from the Run it evaluates, so the executor can mark the row with it: an
	// escalate of one run never quiets the same reason in the run that reuses
	// the pane. The manager row and the user-question rows carry 0.
	RunID    int64
	Task     string
	Pane     string
	Text     string
	Rule     string
	Reason   string
	Question *decide.Question
	// FinishedID is the finished task a manager nudge after no open task is
	// for. The executor stores it as manager.nudged-after once the nudge is
	// carried out, so it never needs to parse Text. Empty for every other action.
	FinishedID string
	// IdlePeriod and UnreasonedPeriod are the periods a manager nudge is for; the
	// executor stores them as manager.nudged-idle and manager.nudged-unreasoned.
	IdlePeriod, UnreasonedPeriod time.Time
	// WakePeriod is the idle episode a "wake" or "stopwake-escalate" action
	// belongs to; the executor stores it in the wake mark. Zero for every other
	// action, so withMarkers and the existing kinds are unaffected.
	WakePeriod time.Time
}

// stallAfter returns the effective stall bound: StallAfter, or 10 minutes when zero or negative.
func stallAfter(d time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return 10 * time.Minute
}

// Evaluate returns actions for the watchdog rules table.
//
// Decider threshold rule (decision of the project manager 2026-11-10):
// the threshold applies ONLY to a typed probability; a decider with p=empty
// (openai_compat) may act when Reversible=true. The chain already implements it.
//
// Returns the actions in the order of the runs, then the manager row, then the user questions.
// At most ONE action per run per call.
// Evaluate never mutates its input. Evaluate is deterministic.
func Evaluate(in Input) []Action {
	var actions []Action
	effectiveStall := stallAfter(in.StallAfter)

	// Process runs in order. Each action carries the run it belongs to.
	for _, run := range in.Runs {
		action := evaluateRun(run, in.Now, effectiveStall, in.RosterLeft)
		if action.Kind != "none" {
			action.RunID = run.RunID
			actions = append(actions, action)
		}
	}

	// Manager idle rows with an open task: no recorded reason, then row (f).
	// A stopped newest task takes row (f)'s stop nudge even with open tasks, and
	// that nudge replaces the plain "what next?" on the tick it fires. A
	// readable TERHALANG block (STOPWAKE, GitHub #61 stage 2) holds both rows
	// for this tick: a manager that filed the official format is lawfully
	// stopped and must not be nudged past it. The no-open-task branch below and
	// every run row are NOT gated by ManagerBlocked.
	if !in.ManagerBlocked {
		if in.ManagerIdle && in.OpenTasks > 0 && in.NewestStatus == "stopped" && in.NewestFinished != in.NudgedAfter {
			if action := evaluateFinishedManager(in); action.Kind != "none" {
				actions = append(actions, action)
			} else {
				actions = append(actions, evaluateOpenTaskManager(in)...)
			}
		} else {
			actions = append(actions, evaluateOpenTaskManager(in)...)
		}
	}

	// STOPWAKE (GitHub #61 stage 2): wake an idle manager with an active ticket
	// and no TERHALANG report past the per-repo threshold; once the attempts are
	// spent, offer the exhausted escalate (the executor writes it at most once
	// per episode, so re-offering it each tick is intended).
	if action := evaluateStopWake(in); action.Kind != "none" {
		actions = append(actions, action)
	}

	// Row (f), no open task (D-10): the manager may rightly wait with nothing
	// queued, so this branch only nudges, and never escalates. The all-idle row
	// also counts live idle workers.
	if in.ManagerIdle && in.OpenTasks == 0 {
		action := evaluateNoTicketManager(in)
		if action.Kind != "none" {
			actions = append(actions, action)
		}
	}

	// User questions (g, h)
	for _, q := range in.UserQuestions {
		action := evaluateUserQuestion(q, in.Rules)
		if action.Kind != "none" {
			actions = append(actions, action)
		}
	}

	return actions
}

// evaluateRun evaluates one run against rows a-e.
func evaluateRun(run Run, now time.Time, effectiveStall time.Duration, rosterLeft func(task string) bool) Action {
	// Unknown counts fail closed: no count-limited action, one escalate.
	if run.HistoryUnavailable {
		return Action{
			Kind:   "escalate",
			Task:   run.Task,
			Pane:   run.Pane,
			Reason: "history unavailable",
		}
	}

	// A run whose status is unknown only because a source failed gets nothing.
	if run.SourceError {
		return Action{Kind: "none"}
	}

	// Row a: Pane has no agent after launch. It acts only once the flow's own
	// start window has passed: herdr needs a moment to see the agent a launch
	// started, and the flow waits startGrace for exactly that. A run whose
	// start is unknown (zero StartedAt) is never past the window, so it gets
	// no relaunch from this row (fail closed).
	if run.Launched && !run.HasAgent && startExpired(run, now) {
		if run.Counts.Relaunches == 0 {
			return Action{
				Kind:   "relaunch",
				Task:   run.Task,
				Pane:   run.Pane,
				Reason: "pane has no agent after launch",
			}
		}
		return Action{
			Kind:   "escalate",
			Task:   run.Task,
			Pane:   run.Pane,
			Reason: "pane has no agent after relaunch",
		}
	}

	// Row b: Agent blocked on a dialog
	if run.Status == "blocked" {
		if run.Dialog != nil && run.Dialog.Kind == "permission" {
			return permissionAction(run)
		}
		if run.Dialog != nil {
			return Action{
				Kind:     "decide",
				Task:     run.Task,
				Pane:     run.Pane,
				Question: run.Dialog,
				Reason:   "agent blocked on dialog",
			}
		}
		return Action{
			Kind:   "escalate",
			Task:   run.Task,
			Pane:   run.Pane,
			Reason: "agent blocked without dialog",
		}
	}

	// The shared rule (report.WaitingForReview): a filed report together with an
	// active reviewer is a writer waiting for its review. Rows c, d and e never
	// act on it: no nudge, no resume, no escalate.
	if report.WaitingForReview(run.ReportFiled, run.ReviewerActive) {
		return Action{Kind: "none"}
	}

	// Provider-error gate (GitHub #60): a pane whose last turn ended on a
	// non-transient provider error waits on its provider, so rows c and d must
	// not type into it. After StallAfter of silence it gets one escalate
	// naming the error; the executor's dedupe (watch_escalate.go) keeps that
	// row strictly one per block, across unmarked gap rows and restarts.
	if run.ProviderError != "" && (run.Status == "idle" || run.Status == "done") {
		if run.LastOutput.IsZero() || now.Sub(run.LastOutput) < effectiveStall {
			return Action{Kind: "none"}
		}
		return Action{
			Kind:   "escalate",
			Task:   run.Task,
			Pane:   run.Pane,
			Reason: "provider error: " + run.ProviderError,
		}
	}

	// Row c: Agent idle or done without a report (done without report is row c, but done with report is complete - no action).
	// Like row e, it acts only after StallAfter of silence: a freshly launched
	// pane is idle for a moment before it processes its brief, and a nudge then
	// would interrupt it. A zero LastOutput is unknown silence, so no action.
	if (run.Status == "idle" || run.Status == "done") && !run.ReportFiled {
		if run.LastOutput.IsZero() || now.Sub(run.LastOutput) < effectiveStall {
			return Action{Kind: "none"}
		}
		if run.Counts.Nudges == 0 {
			return Action{
				Kind:   "nudge",
				Task:   run.Task,
				Pane:   run.Pane,
				Reason: "agent " + run.Status + " without report",
			}
		}
		// The nudge already spent the cap, so the next step is the escalate,
		// but only after another StallAfter of silence since the nudge. The
		// silence that earned the nudge is already old, so without this the
		// next tick (30s later) would escalate. An unknown nudge time (zero
		// LastNudge) must not silence the row forever: the silence is then
		// measured from LastOutput, which is known and already old here.
		if !run.LastNudge.IsZero() && now.Sub(run.LastNudge) < effectiveStall {
			return Action{Kind: "none"}
		}
		return Action{
			Kind:   "escalate",
			Task:   run.Task,
			Pane:   run.Pane,
			Reason: "agent " + run.Status + " without report after nudge",
		}
	}

	// Completed runs (done with report filed) are excluded from all further watchdog actions
	if run.Status == "done" && run.ReportFiled {
		return Action{Kind: "none"}
	}

	// Row e: Lesson from anjir v1 - finished deliverable next to idle process.
	// The shared rule above already excluded a filed report with an active
	// reviewer, so this row only sees a writer whose reviewer is not active.
	if run.Status == "idle" && run.ReportFiled && run.Writer {
		stalled := !run.LastOutput.IsZero() && now.Sub(run.LastOutput) >= effectiveStall
		if stalled {
			if run.Counts.Nudges == 0 {
				return Action{
					Kind:   "nudge",
					Task:   run.Task,
					Pane:   run.Pane,
					Reason: "writer idle with report filed but no reviewer active",
				}
			}
			return Action{
				Kind:   "escalate",
				Task:   run.Task,
				Pane:   run.Pane,
				Reason: "writer idle with report filed but no reviewer active after nudge",
			}
		}
	}

	// Row d: No output for StallAfter (treat nil rosterLeft as false)
	if !run.LastOutput.IsZero() && now.Sub(run.LastOutput) >= effectiveStall {
		if run.Counts.Resumes == 0 {
			return Action{
				Kind:   "resume",
				Task:   run.Task,
				Pane:   run.Pane,
				Reason: "no output for stall duration",
			}
		}
		// Treat nil rosterLeft as false (no alternatives)
		if rosterLeft != nil && rosterLeft(run.Task) && run.Counts.ModelSwitches == 0 {
			return Action{
				Kind:   "switch-model",
				Task:   run.Task,
				Pane:   run.Pane,
				Reason: "no output after resume, roster has alternatives",
			}
		}
		return Action{
			Kind:   "escalate",
			Task:   run.Task,
			Pane:   run.Pane,
			Reason: "no output after resume and model switch",
		}
	}

	return Action{Kind: "none"}
}

// truncateRunes cuts s to at most n runes.
func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// startExpired reports whether a launched run is past its start window, the
// only time row a may act. An unknown start (zero StartedAt) is never past it.
func startExpired(run Run, now time.Time) bool {
	return !run.StartedAt.IsZero() && now.Sub(run.StartedAt) >= startGrace
}
