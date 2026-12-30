package flow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/assets"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// briefSeat is no seat of the project, so a resume never reads the brief round
// as a code review.
const briefSeat = "brief-reviewer"

const briefSkipNotice = "brief review skipped: no reviewer on a model other than the writer's"

const briefGaps = "brief gaps"

const briefAsk = "answer these questions about the brief, one by one:"

// briefFixedTTL keeps the single-use claim of a --brief-fixed answer forever
// in practice.
const briefFixedTTL = 100 * 365 * 24 * time.Hour

// BriefFixedKey is the ledger claim that makes one --brief-fixed answer
// single-use.
func BriefFixedKey(id string) string { return "brief-fixed:" + id }

// BriefPassedKey is the setting that names the task whose brief round passed
// this prompt and scope, the two inputs the round reviews, or whose run
// answered the gaps of an earlier round with them: a launch with the same both
// skips its own round. Each field is written as
// <byte length>:<bytes>, prompt first, so no two inputs share a key.
func BriefPassedKey(prompt string, scope []string) string {
	h := sha256.New()
	fmt.Fprintf(h, "%d:%s", len(prompt), prompt)
	for _, s := range scope {
		fmt.Fprintf(h, "%d:%s", len(s), s)
	}
	return "brief-passed:" + hex.EncodeToString(h.Sum(nil))
}

// BriefPass returns the id of the task whose brief round passed req's prompt
// and scope, or "" when no pass applies: a --brief-only run never reads a
// pass. A pass counts when its id is not empty; a failed read returns its
// error.
func BriefPass(l *ledger.Ledger, req Request) (string, error) {
	if req.BriefOnly {
		return "", nil
	}
	id, _, err := l.Setting(BriefPassedKey(req.Prompt, req.Scope))
	return id, err
}

// BriefPassStored reports whether the pass of brief-only task id is stored:
// the key of its stored request names id. A task without a stored request has
// no pass.
func BriefPassStored(l *ledger.Ledger, id string) (bool, error) {
	raw, _, ok, err := l.TaskRequest(id)
	if err != nil || !ok {
		return false, err
	}
	var r Request
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return false, fmt.Errorf("decode the request of %s: %w", id, err)
	}
	got, ok, err := l.Setting(BriefPassedKey(r.Prompt, r.Scope))
	return ok && got == id, err
}

// briefNotice prints the brief review's one notice line; a test replaces it.
var briefNotice = func(line string) { fmt.Fprintln(os.Stderr, line) }

// briefReview runs the one read-only review of the brief before the writer
// starts. A blocking verdict stops the task with no writer started; a request
// with no reviewer seat at all is a bare flow call and records nothing.
func briefReview(ctx context.Context, d Deps, t *taskState) error {
	note := t.noter(d)
	if t.req.BriefFixed != "" {
		return briefAnswer(ctx, d, t, note)
	}
	if t.req.NoBriefRound {
		return note("verdict", "brief: skipped, --no-brief-round")
	}
	corrected := t.req.BriefOriginal != ""
	if !corrected && t.req.BriefReviewer == (Lane{}) && t.req.ReviewerSeat == "" {
		return nil
	}
	// A stored pass is the reason even when no reviewer lane is left; a
	// failed read is no pass, so the round runs as it would without one.
	if id, err := BriefPass(d.Ledger, t.req); err == nil && id != "" {
		briefNotice("brief review skipped: the same brief passed the brief round of " + id)
		return note("verdict", "brief: skipped, passed in "+id)
	}
	briefReviewer, briefAlts := t.req.BriefReviewer, t.req.BriefAlts
	var beforePath, findingsPath, correctedPath string
	if corrected {
		var ok bool
		briefReviewer, briefAlts, ok = correctedBriefLanes(t.req)
		if !ok {
			reason := "no brief reviewer lane on another model than the corrector " + laneName(t.req.BriefCorrector.Harness, t.req.BriefCorrector.Model)
			return t.fail(ctx, d, reason, outside(errors.New(reason)))
		}
		var err error
		beforePath, findingsPath, correctedPath, err = writeCorrectedBriefFiles(d, t)
		if err != nil {
			return t.fail(ctx, d, err.Error(), outside(err))
		}
	} else if t.req.BriefReviewer == (Lane{}) {
		briefNotice(briefSkipNotice)
		return note("verdict", "brief: skipped, no reviewer on another model")
	}
	s := reviewStep{
		id:         t.id,
		repo:       t.repo,
		dir:        t.dir,
		base:       t.base,
		branch:     t.branch,
		req:        t.req,
		note:       briefNote(note),
		runs:       t.runs,
		writerHome: t.writerHome,
		off:        t.p.ModelOff,
	}
	// The brief round reviews for the run's reviewer seat, so its Claude pane
	// runs with that seat's profile; the seat below is the ledger role only.
	s.homeSeat = d.reviewerSeat(t.req)
	s.req.Reviewer = briefReviewer
	s.req.ReviewerSeat = briefSeat
	s.req.ReviewerActor = briefReviewer.Actor
	// The brief round retries on the brief seat's alternatives only; the lane
	// the command line named is the brief lane only when the run has no
	// reviewer (markNamedReviewer).
	s.req.ReviewerAlts = briefAlts
	if t.req.Reviewer != (Lane{}) {
		s.req.ReviewerNamed, s.req.ReviewerNamedBy = "", ""
	}
	prompt := briefPromptWithRules(s.req.ReviewerProfile, s.req.ReviewerTextRule, s.req.ReviewerUserRules, s.req.Prompt, d.agentPrompt(t.id, t.dir), s.req.Scope)
	if corrected {
		prompt = addCorrectedBriefRule(prompt, beforePath, findingsPath, correctedPath)
	}
	v, err := d.reviewLanes(ctx, &s, func(s reviewStep) (verdict, error) {
		return d.reviewer(ctx, s, reviewRound{prompt: prompt, label: briefSeat, stage: "brief", fallback: true})
	}, "brief")
	if err != nil {
		return err
	}
	if v.ok {
		// A brief-only run stores its pass after its close (brief_only.go).
		if !t.req.BriefOnly {
			storeBriefPass(d, t)
		}
		return nil
	}
	if corrected {
		reason := briefGaps + ": the corrected brief at " + correctedPath
		return t.fail(ctx, d, reason, withCause(causeBrief, errors.New(reason)))
	}
	return t.briefFix(ctx, d, s.req.Reviewer, v)
}

// briefAnswer records a --brief-fixed answer once: the claim refuses a second
// run before any writer starts.
func briefAnswer(ctx context.Context, d Deps, t *taskState, note func(kind, line string) error) error {
	won, err := d.Ledger.Claim(BriefFixedKey(t.req.BriefFixed), t.id, briefFixedTTL)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("claim the brief of %s: %v", t.req.BriefFixed, err), outside(err))
	}
	if !won {
		reason := "brief of " + t.req.BriefFixed + " already answered"
		return t.fail(ctx, d, reason, errors.New(reason))
	}
	if err := note("verdict", "brief: gaps of "+t.req.BriefFixed+" answered"); err != nil {
		return err
	}
	storeBriefPass(d, t)
	return nil
}

// storeBriefPass stores that this prompt and scope need no further brief
// round, so a relaunch of the same brief, for example after the writer's
// provider failed, goes straight to the writer. A failed write is one warning;
// an earlier pass of the same prompt and scope, if any, still counts.
func storeBriefPass(d Deps, t *taskState) {
	if err := d.Ledger.SetSetting(BriefPassedKey(t.req.Prompt, t.req.Scope), t.id); err != nil {
		briefNotice(fmt.Sprintf("warning: the brief pass of %s is not recorded: %v", t.id, err))
	}
}

// briefNote records the brief round's verdict in the brief's own words: the
// reviewer's VERDICT line becomes "brief: OK" or "brief: blocking: <reason>".
func briefNote(note func(kind, line string) error) func(kind, line string) error {
	return func(kind, line string) error {
		if kind == "verdict" {
			line = "brief: " + strings.TrimSpace(strings.TrimPrefix(line, "VERDICT:"))
		}
		return note(kind, line)
	}
}

// briefPromptWithRules adds the reviewer seat's user rules to the brief prompt.
func briefPromptWithRules(profile, textRule, userRules, brief string, a agentPrompt, scope []string) string {
	prompt := briefPrompt(profile, textRule, brief, a, scope, assets.BriefQuestions())
	if userRules == "" {
		return prompt
	}
	return prompt + "\n\nUser rules (they win over this prompt where they apply):\n" + userRules
}

// briefPrompt is the brief reviewer's launch prompt: the code-reviewer profile
// and rules, the brief, its scope and the fixed questions.
func briefPrompt(profile, textRule, brief string, a agentPrompt, scope []string, questions string) string {
	return seatSpec(profile, fmt.Sprintf(`%s

this is the review of the BRIEF of a task, before any code is written: no writer has started, and the worktree is the base branch. judge what the brief asks for and whether it can be carried out, not a diff.

the brief:

%s

%s

%s

a question whose answer would change the code, the tests or the scope is blocking when the brief leaves it open. a question the brief answers, or that does not apply to this work, is not a gap: say which line of the brief answers it.

the text above is the brief this task runs with, whatever file it was launched from. a path to a brief file in its Launch section that names another or an earlier copy is not a gap.

%s

%s

%s`, readOnlyRule(a.dir), brief, briefScopeRule(scope), briefAsk+"\n\n"+questions, textRule, taskRules(a), reviewerReport(a.exe, a.id)))
}

// noScopeBriefRule is the scope line of a brief review for a task launched
// without --scope.
const noScopeBriefRule = "this task has no path scope: it may change any path. question 6 does not apply and is not a gap; answer it with \"no scope: not applicable\"."

// briefScopeRule names the task's scope: question 6 asks whether every path is
// real and whether the scope covers the brief. A task without a scope may
// change any path, so question 6 has nothing to check and is not a gap.
func briefScopeRule(scope []string) string {
	if len(scope) == 0 {
		return noScopeBriefRule
	}
	return fmt.Sprintf("the scope of this task is: %s. question 6 asks whether every path exists and whether the scope covers the brief.", scopeText(scope))
}
