package watchdog

import (
	"context"
	"strings"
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
	// Writer is set when the run fills a writer seat other than the
	// code-writer; the code-writer role counts as a writer without it.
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
	Dialog         *decide.Question
	Counts         Counts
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
	// NudgedAfter is the finished task id the manager was last nudged after
	// (the ledger setting manager.nudged-after); empty when unset.
	NudgedAfter string
	// ManagerBackground reports that the manager screen shows background work
	// (D-14). Row (f) with no open task then waits the full stall bound, not
	// managerFinishedWait. The observer sets it; false when unknown.
	ManagerBackground bool
	RosterLeft        func(task string) bool
	UserQuestions     []UserQuestion
	Rules             []Rule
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
	Kind string // "none", "relaunch", "nudge", "resume", "switch-model", "decide", "answer", "escalate"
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
}

// forbiddenWords are words that must always go to the user.
var forbiddenWords = map[string]struct{}{
	"delete":     {},
	"install":    {},
	"push":       {},
	"merge":      {},
	"force-push": {},
	"remove":     {},
	"rm":         {},
	"uninstall":  {},
	"publish":    {},
	"release":    {},
}

// containsForbiddenWord reports whether s contains a forbidden word.
func containsForbiddenWord(s string) bool {
	for _, word := range tokenize(s) {
		if _, ok := forbiddenWords[word]; ok {
			return true
		}
	}
	return false
}

// tokenize lowercases s and splits it into words on spaces and punctuation.
func tokenize(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !isWordRune(r)
	})
}

// isWordRune reports whether r is a letter or digit. Underscore is punctuation
// here, so "push_changes" splits into "push" and "changes".
func isWordRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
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

	// Manager idle row (f). A manager that waits for its running tickets is
	// not idle, so the row acts only when no run is live.
	if in.ManagerIdle && in.OpenTasks > 0 && len(in.Runs) == 0 {
		action := evaluateManager(in)
		if action.Kind != "none" {
			actions = append(actions, action)
		}
	}

	// Row (f), no open task (D-10): the manager may rightly wait with nothing
	// queued, so this branch only nudges, once per finished task, and never
	// escalates.
	if in.ManagerIdle && in.OpenTasks == 0 && len(in.Runs) == 0 {
		action := evaluateFinishedManager(in)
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
	if run.Status == "idle" && run.ReportFiled && (run.Role == "code-writer" || run.Writer) {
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

// permissionCountdown is the text Claude Code shows under a tool permission
// prompt while the harness will block the request by itself when the countdown
// ends.
const permissionCountdown = "automatically block this request in"

// permissionAction is row b for a tool permission prompt. The watchdog never
// answers it, not by a rule, a decider or a shortcut. While the countdown is on
// screen the harness blocks the request by itself, so the action is a no-op.
// Without a countdown the session waits for the user, so the row escalates once
// (the executor dedupes it per episode). The no-op is Kind "none", which
// Evaluate drops, so no ledger row is written for it.
func permissionAction(run Run) Action {
	if strings.Contains(run.Dialog.Text, permissionCountdown) {
		return Action{
			Kind:   "none",
			Reason: "permission prompt: the harness blocks it by itself",
		}
	}
	return Action{
		Kind:   "escalate",
		Task:   run.Task,
		Pane:   run.Pane,
		Reason: "permission prompt waits for the user: " + truncateRunes(commandLine(run.Dialog.Text), 120),
	}
}

// commandLine returns the line of a dialog text that names the command: the
// first line with a backquoted span, else the first non-empty line.
func commandLine(text string) string {
	var first string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.Count(line, "`") >= 2 {
			return line
		}
		if first == "" {
			first = line
		}
	}
	return first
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

// evaluateManager evaluates the manager idle row (f).
// Unknown ManagerIdleSince (zero value) yields no action. The row nudges once
// per idle episode; after that it waits another full stall bound and then
// escalates once, so a manager that is still idle is not nudged every tick.
// The idle time runs from managerIdleStart, so a gap between two runs of one
// flow is not counted as idle.
func evaluateManager(in Input) Action {
	effectiveStall := stallAfter(in.StallAfter)

	// Unknown idle start time (zero value) - no action
	if in.ManagerIdleSince.IsZero() {
		return Action{Kind: "none"}
	}

	idleDuration := in.Now.Sub(managerIdleStart(in))

	if idleDuration < effectiveStall {
		return Action{Kind: "none"}
	}

	if in.ManagerNudges == 0 {
		return Action{
			Kind:   "nudge",
			Text:   "what next?",
			Reason: "manager idle with open tasks",
		}
	}

	// The episode already spent its one nudge. Escalate only after another
	// full stall bound, and the executor's escalate dedupe keeps it to one.
	if idleDuration < 2*effectiveStall {
		return Action{Kind: "none"}
	}

	return Action{
		Kind:   "escalate",
		Text:   "what next?",
		Reason: "manager idle with open tasks after a nudge",
	}
}

// managerIdleStart is the instant row (f) with open tasks measures idleness
// from: the later of ManagerIdleSince and LastRunLive. A zero LastRunLive is
// unknown, so ManagerIdleSince alone counts.
func managerIdleStart(in Input) time.Time {
	if in.LastRunLive.After(in.ManagerIdleSince) {
		return in.LastRunLive
	}
	return in.ManagerIdleSince
}

// managerFinishedWait is how long an idle manager with no open task waits before
// row (f) nudges it after a finished task (D-14). It is a constant, not a
// setting. A manager whose screen shows background work waits the full stall
// bound instead.
const managerFinishedWait = 60 * time.Second

// evaluateFinishedManager evaluates row (f) with no open task (D-10). It nudges
// the idle manager once per finished task: NewestFinished must be set and differ
// from NudgedAfter, and the idle episode must have lasted managerFinishedWait,
// or the full stall bound when ManagerBackground is set (D-14). The idle-episode
// count (ManagerNudges) does not gate it. It never escalates.
func evaluateFinishedManager(in Input) Action {
	if in.NewestFinished == "" || in.NewestFinished == in.NudgedAfter {
		return Action{Kind: "none"}
	}

	// Unknown idle start time (zero value) - no action
	if in.ManagerIdleSince.IsZero() {
		return Action{Kind: "none"}
	}

	wait := managerFinishedWait
	if in.ManagerBackground {
		wait = stallAfter(in.StallAfter)
	}
	if in.Now.Sub(in.ManagerIdleSince) < wait {
		return Action{Kind: "none"}
	}

	return Action{
		Kind:       "nudge",
		Text:       "what next? (" + in.NewestFinished + " finished; no ticket is open; if you wait for the user, say so in one line and keep waiting)",
		Reason:     "manager idle with no open task after " + in.NewestFinished,
		FinishedID: in.NewestFinished,
	}
}

// evaluateUserQuestion evaluates a user question against rules (g, h).
// Ignores rules with blank Contains matchers.
func evaluateUserQuestion(q UserQuestion, rules []Rule) Action {
	// Row h: Forbidden word in question - escalate
	if containsForbiddenWord(q.Text) {
		return Action{
			Kind:   "escalate",
			Task:   q.ID,
			Reason: "needs the user",
		}
	}

	// Row g: First matching rule wins (ignore blank Contains)
	for _, rule := range rules {
		// Ignore rules with empty or whitespace-only Contains
		if strings.TrimSpace(rule.Contains) == "" {
			continue
		}
		if strings.Contains(strings.ToLower(q.Text), strings.ToLower(rule.Contains)) {
			return Action{
				Kind:   "answer",
				Task:   q.ID,
				Text:   rule.Answer,
				Rule:   rule.Name,
				Reason: "rule " + rule.Name + " answered question " + q.ID,
			}
		}
	}

	return Action{Kind: "none"}
}

// Resolve runs a question through a decide chain and returns an action.
// An answered question gives Action{Kind: "answer", Text: the Choice, Question: &q}
// plus the event line from Answer.EventLine(q).
// An undecided question gives Action{Kind: "escalate", Reason: "needs the user"}.
func Resolve(ctx context.Context, chain decide.Chain, q decide.Question) (Action, string) {
	// A tool permission prompt never reaches a decider: the harness or the
	// user answers it, so the chain is not consulted and nothing is typed.
	if q.Kind == "permission" {
		return Action{
			Kind:     "escalate",
			Reason:   "permission prompt waits for the user",
			Question: &q,
		}, decide.UserLine(q, nil)
	}
	result, err := chain.Decide(ctx, q)
	if err != nil {
		return Action{
			Kind:     "escalate",
			Reason:   "needs the user",
			Question: &q,
		}, decide.UserLine(q, append(result.Trail, err.Error()))
	}

	if result.Decided {
		eventLine := result.Answer.EventLine(q)
		return Action{
			Kind:     "answer",
			Text:     result.Answer.Choice,
			Question: &q,
		}, eventLine
	}

	return Action{
		Kind:     "escalate",
		Reason:   "needs the user",
		Question: &q,
	}, decide.UserLine(q, result.Trail)
}
