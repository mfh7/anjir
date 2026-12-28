package flow

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/internal/flow/internal/plan"
)

// repoRuleFiles lists, in prompt order, the rule files a repository may keep at
// the root of its worktree. A prompt names the files that exist there and never
// their content.
var repoRuleFiles = []string{"CLAUDE.md", "AGENTS.md", "CONTRIBUTING.md", ".github/CONTRIBUTING.md"}

// The two voices of the rule line: a writer is told what to do with git, a
// reviewer only what to check the change against.
const (
	repoRuleWriter   = "writer"
	repoRuleReviewer = "reviewer"
)

// maxTailRunes bounds the failing test output sent back to the worker on a
// fix.
const maxTailRunes = 2000

// seatSpec opens a prompt with the seat's profile, then a blank line. An empty
// profile leaves the text as it is.
func seatSpec(profile, text string) string {
	if profile == "" {
		return text
	}
	return profile + "\n\n" + text
}

// agentPrompt is what every agent prompt needs to name its agent's place: the
// executable that files the report (POSIX-quoted in the prompt), the task ID,
// and the absolute path of the task's worktree.
type agentPrompt struct {
	exe string
	id  string
	dir string
	// apply marks an apply-mode prompt: the change is left uncommitted for the
	// repository's own tool, so a fix prompt asks for no commit.
	apply bool
	// repoRules holds the rule files found at the root of the worktree. Nil
	// means the repository rules are not named: a prompt whose worktree holds
	// none of the files, and every prompt of a squash-mode run, names no rule
	// file. Deps.agentPrompt fills it through withRepoRules in apply mode.
	repoRules []string
}

// withRepoRules fills repoRules with the repoRuleFiles that exist at the root of
// the worktree as regular files, in list order. It reads no file content.
func (a agentPrompt) withRepoRules() agentPrompt {
	var found []string
	for _, name := range repoRuleFiles {
		info, err := os.Stat(filepath.Join(a.dir, name))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		found = append(found, name)
	}
	a.repoRules = found
	return a
}

// repoRulesLine is the sentence that points an agent at the repository's own
// rules: the writer's voice says who lands the change, the reviewer's only what
// to check. It is empty when the worktree holds no rule file.
func repoRulesLine(files []string, role string) string {
	if len(files) == 0 {
		return ""
	}
	named := strings.Join(files, ", ")
	if role == repoRuleWriter {
		return fmt.Sprintf("this repository has its own rule files at the root of this worktree: %s. follow them for code style, formatting and tests; for git, anjir2's rule wins: do not run the repository's commit, push, PR, merge or release steps (anjir2 records your changes itself).", named)
	}
	return fmt.Sprintf("this repository has its own rule files at the root of this worktree: %s. check the change against them for code style, formatting and tests.", named)
}

// repoRulesParagraph is repoRulesLine as its own paragraph, or "" when the
// line is empty.
func repoRulesParagraph(files []string, role string) string {
	line := repoRulesLine(files, role)
	if line == "" {
		return ""
	}
	return "\n\n" + line
}

// agentPrompt is the prompt plumbing of a task: the executable and the
// worktree an agent works in. An apply-mode task names the repository's own rule
// files in every prompt that asks an agent to work on the change.
func (d Deps) agentPrompt(id, dir string) agentPrompt {
	a := agentPrompt{exe: d.Exe, id: id, dir: dir, apply: d.landApply}
	if !a.apply {
		return a
	}
	return a.withRepoRules()
}

// worktreeRule pins a writer to its worktree, near the start of its prompt. A
// worker that edited the main checkout instead of its own worktree lost a
// session's work once: the brief named the main checkout by absolute path.
func worktreeRule(dir string) string {
	return fmt.Sprintf("your working directory is %s. Work ONLY there: run every command with that directory as the current directory; never cd to another directory of this repository (reading files elsewhere is fine) and never write outside it.", dir)
}

// reviewSite tells a reviewer where the task's worktree is, that its copy for
// running goes to a temporary directory, and that it writes nowhere.
func reviewSite(dir string) string {
	return fmt.Sprintf("the review happens in %s. read that worktree freely, but copy it to a temporary directory to run the project, and never write in %s or in any other checkout of this repository.", dir, dir)
}

// scratchRule tells a flow-launched agent where its temporary copies go. The
// flow sets TMPDIR to the task's scratch folder and removes it when the task
// ends; an agent that deleted its own copies (rm -rf) has no way to know that
// the scratch rule of the seat skills applies to it, so every flow prompt
// carries the sentence.
const scratchRule = "your TMPDIR is a scratch folder of this task: keep temporary copies there and do not delete anything there (no rm of your copies): anjir2 removes it."

// stateRule points a flow-launched agent at anjir2 for its task's state. A
// writer that opened a guessed database under the main checkout's .anjir2/
// created a file there, and the landing guard stopped its own ticket.
func stateRule(exe, id string) string {
	return fmt.Sprintf("to read this task's state, use anjir2 commands, such as %s show %s. the one exception to reading files elsewhere: never open, create or change a file in the repository's main checkout (the first directory git worktree list prints), above all under its .anjir2/ folder. a file opened there by hand can be created, and a new file in the main checkout stops the landing.", shellQuote(exe), id)
}

func taskRules(a agentPrompt) string {
	return scratchRule + "\n\n" + stateRule(a.exe, a.id)
}

// workerPrompt is the prompt the worker is launched with: the code-writer
// profile, the worktree rule, the scratch rule, the user's request, the
// reporting instruction and the guard rails. The worker pastes the report line
// into a shell, so the executable path is POSIX-quoted.
func workerPrompt(profile, textRule, userPrompt string, a agentPrompt, scope []string) string {
	return seatSpec(profile, fmt.Sprintf("%s\n\n%s\n\n%s%s\n\n%s%s\n\nwhen done, %s\n\ndo not push; do not merge",
		worktreeRule(a.dir), taskRules(a), userPrompt, writerScopeRule(scope), textRule, repoRulesParagraph(a.repoRules, repoRuleWriter), reportHow(a.exe, a.id, "<short summary>")))
}

// mergeNoteText is the paragraph a merge task's writer prompt carries. It
// names the two shas and the unmerged paths git holds now, and it says which
// case the worktree is in: a merge git left open with MERGE_HEAD, which the
// writer resolves and concludes with one git commit, or a clean --no-ff merge
// git already committed, which asks nothing of the writer. Both cases narrow
// the prompt's guard lines to no NEW merge, a rebase or a push; the clean case
// names no commit step at all.
func mergeNoteText(mergeSHA, mergeBase, testCmd, head string, present bool, paths []string) string {
	if !present {
		return fmt.Sprintf("merge note: this worktree already holds the merge of %s onto %s: git made the --no-ff merge commit, so MERGE_HEAD is not set, nothing needs resolving and nothing is left to conclude. %s", mergeSHA, mergeBase, mergeNarrowClosed)
	}
	if len(paths) == 0 {
		return fmt.Sprintf("merge note: this worktree holds a merge of %s onto %s that git left open, so MERGE_HEAD is set (it holds %s). nothing is unmerged right now: run the project's test command (%s) and conclude this already-started merge with git commit in this worktree. %s", mergeSHA, mergeBase, head, testCmd, mergeNarrowOpen)
	}
	return fmt.Sprintf("merge note: this worktree holds a merge of %s onto %s that git left open, so MERGE_HEAD is set. the unmerged paths, %d of them: %s. resolve every conflict, run the project's test command (%s), leave no unmerged paths, and conclude this already-started merge with git commit in this worktree. %s", mergeSHA, mergeBase, len(paths), UnmergedPathsText(paths), testCmd, mergeNarrowOpen)
}

// mergeNarrowOpen narrows a merge prompt's guard lines for an open merge: the
// one git write it allows is the commit that concludes the merge git started.
// Only the writer of that merge reads it, so the ordinary rule stays as it is
// for every other writer.
const mergeNarrowOpen = "for this merge the guard lines that forbid a merge, a rebase, a push and the repository's own commit steps narrow to: start no NEW merge, rebase or push, and git commit in this worktree concludes only the merge that is already open."

// mergeNarrowClosed is mergeNarrowOpen's clean-merge form: git already made
// the merge commit, so nothing is left to conclude and no commit is allowed.
const mergeNarrowClosed = "for this merge the guard lines that forbid a merge, a rebase, a push and the repository's own commit steps narrow to: start no NEW merge, rebase or push."

// writerScopeRule is the scope sentence of a writer prompt: the paths a writer
// may change, or nothing when the task has no scope.
func writerScopeRule(scope []string) string {
	if len(scope) == 0 {
		return ""
	}
	return fmt.Sprintf("\n\nyou may change files only under these paths: %s. do not create or edit any other file; a change outside them is undone and counts against you.", scopeText(scope))
}

// HandWriterRules is the fixed tail of a hand writer's prompt: worktree,
// scratch, scope, report and guard, from the same pieces as workerPrompt.
func HandWriterRules(exe, id, dir string, scope []string) string {
	rule := writerScopeRule(scope)
	if len(scope) == 0 {
		rule = "\n\nno scope recorded for this task."
	}
	return fmt.Sprintf("%s\n\n%s%s\n\n%s\n\ndo not commit; do not push; do not merge",
		worktreeRule(dir), scratchRule+"\n\n"+stateRule(exe, id), rule, reportHow(exe, id, "<short summary>"))
}

// specPrompt is the spec-writer's launch prompt: the seat profile, the
// worktree rule, the request, the scope rule, the instruction to write only
// .anjir-plan/spec.md, the reporting instruction and the guard rails. The spec
// is short and for the model: it never asks the user anything.
func specPrompt(seat, profile, textRule, userPrompt string, a agentPrompt, scope []string) string {
	return seatSpec(profile, fmt.Sprintf(`%s

%s

%s

you are the %s of this task. write a SHORT spec for the model, not a document for a user: no questions to the user, no approval, no waiting.

write the spec as one markdown file at %s, and change nothing else in this worktree: every change outside %s/ stops the task. do not commit. the spec holds: the requirement and the goal as the request gives them, each goal mapped to an acceptance check, the design decisions, the risks, and the work split.%s

%s

when done, %s

do not push; do not merge`,
		worktreeRule(a.dir), taskRules(a), userPrompt, seat, specPromptPath, planDir, specScopeRule(scope), textRule, reportHow(a.exe, a.id, "<short summary>")))
}

// planPrompt is the plan-writer's launch prompt: the seat profile, the
// worktree rule, the request, the scope rule, the instruction to read the spec
// and write only .anjir-plan/tickets.toml in the format of internal/plan, the
// reporting instruction and the guard rails. The format text is the package's
// own Format constant, so the prompt cannot drift from Parse.
func planPrompt(seat, profile, textRule, userPrompt string, a agentPrompt, scope []string) string {
	return seatSpec(profile, fmt.Sprintf(`%s

%s

%s

you are the %s of this task. read %s and the code in this worktree, then write the plan as one file at %s, and change nothing else in this worktree: every change outside %s/ stops the task. do not commit.

the format of the plan:

%s

at most 12 tickets, each small enough for one session. tier is one-shot unless the ticket touches several modules, a public interface, data or security: then reviewed. add blocks edges only where an order is really needed. if ticket B uses what ticket A builds, ticket A writes blocks = ["B"] and B has no blocks line; blocks lists the tickets that must wait for this ticket, never the tickets this one waits for. a test_cmd is an extra check only, never a replacement of the project's own test command.%s

%s

when done, %s

do not push; do not merge`,
		worktreeRule(a.dir), taskRules(a), userPrompt, seat, specPromptPath, planPromptPath, planDir, plan.Format, specScopeRule(scope), textRule, reportHow(a.exe, a.id, "<short summary>")))
}

// specScopeRule is the scope sentence of the spec phase's prompts: the request
// scope, and that a ticket may only narrow it. An empty scope adds nothing.
func specScopeRule(scope []string) string {
	if len(scope) == 0 {
		return ""
	}
	return fmt.Sprintf("\nthe scope of this request is: %s. a ticket of the plan may only narrow it, never widen it.", scopeText(scope))
}

// fixPrompt asks the worker to repair what the gate failed: the tail of the
// failing test output when a test failed, and for each changed file outside
// the scope the command that puts it back to its base version. The base
// branch and the scope are named so the worker can restore the files.
func fixPrompt(a agentPrompt, base string, scope []string, g gate) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", worktreeRule(a.dir))
	if g.testErr != nil {
		fmt.Fprintf(&b, "the project test command failed:\n\n%s\n\n", tail(g.out, maxTailRunes))
	}
	if len(g.off) > 0 {
		if len(scope) > 0 {
			fmt.Fprintf(&b, "these changed files are outside the paths this task may change (%s):\n\n", scopeText(scope))
		} else {
			b.WriteString("these changed files may not be changed by this task:\n\n")
		}
		for _, f := range g.off {
			fmt.Fprintf(&b, "%s: restore it with git checkout %s -- %s, or git rm -- %s if %s does not have it\n",
				f, base, shellQuote(f), shellQuote(f), base)
		}
		b.WriteString("\nrestore each of them, do not change other files" + fixCommitRule(a) + ".\n\n")
		if len(g.held) > 0 {
			fmt.Fprintf(&b, "%s belong to the %s seat, so this task never changes them: list the document changes the task needs in your report, for a ticket of that seat.\n\n", strings.Join(g.held, ", "), strings.Join(g.owners, " and "))
		}
	}
	fmt.Fprintf(&b, "fix the problems above, then when done %s\n\ndo not push; do not merge%s",
		reportHow(a.exe, a.id, "<short summary>"), repoRulesParagraph(a.repoRules, repoRuleWriter))
	return b.String()
}

// fixCommitRule is the tail of the restore sentence of a fix prompt: a
// squash-mode worker commits its restore; an apply-mode worker does not, because
// the flow commits what the writer leaves and a repository hook may refuse the
// agent's own commit.
func fixCommitRule(a agentPrompt) string {
	if a.apply {
		return ""
	}
	return ", then commit"
}

// baseMovedRule tells a reviewer which diff belongs to the task. Tasks run in
// parallel and land on the base while others are still being reviewed, so the
// tip of the base moves. A reviewer that diffed against the base itself (two
// dots) saw the landed work of other tasks as out-of-scope changes of this one
// and blocked a correct backend (benchmark attempt 10).
func baseMovedRule(base string) string {
	return fmt.Sprintf("the branch %s may have moved while this task ran, because other tasks landed on it. only the three-dot diff (git diff %s...HEAD) and the diffstat above belong to this task. never judge the task by git diff %s or git diff %s HEAD (two dots, or the tip itself): that shows what other tasks landed as if this task had changed it. a file that your own diff shows but the diffstat above does not list was landed by another task: ignore it, it is neither part of this review nor outside the scope.",
		base, base, base, base)
}

// reviewerPrompt is the reviewer's launch prompt: the code-reviewer profile,
// the site of the review, the request, the read-only rules, the scope and
// diffstat of the branch against the base, the instruction to run the project
// and not only read the diff, and the verdict line the message must end with.
// The executable path is POSIX-quoted.
func reviewerPrompt(profile, textRule, request string, a agentPrompt, base string, scope []string, stat string) string {
	return seatSpec(profile, fmt.Sprintf("%s\n\n%s review the diff of this worktree branch against %s (git diff %s...HEAD) for bugs against the request above.\n%s\n\n%s\n\ndiffstat against %s:\n%s\n\n%s\n\n%s\n\n%s%s\n\n%s\n\n%s",
		request, readOnlyRule(a.dir), base, base, reviewSite(a.dir), scopeRule(scope), base, stat, baseMovedRule(base), runInCopy, textRule, repoRulesParagraph(a.repoRules, repoRuleReviewer), taskRules(a), reviewerReport(a.exe, a.id)))
}

// verifyPrompt is the verification round's launch prompt: the code-reviewer
// profile, the site of the review, the request, the read-only rules, the scope
// and diffstat, and the blocking findings of the first review (tail-limited).
// The reviewer checks only whether each finding is really fixed, by running the
// project, and that the fix broke nothing else. It ends with the same report
// instruction as the review.
func verifyPrompt(profile, textRule, request string, a agentPrompt, base string, scope []string, stat, findings string) string {
	return seatSpec(profile, fmt.Sprintf(`%s

%s

%s

this is the verification of a fix. an independent review of this work found the blocking problems below, and the worker has fixed them. the findings, the tail of that review's message:

%s

check ONLY two things: whether each blocking finding above is really fixed, and whether the fix broke anything else. do not review the rest of the diff again. verify each fix by running the project, not by reading the diff. any finding that is not fixed is a blocking finding.

%s

%s

%s%s

%s

diffstat against %s:
%s

%s

%s`,
		request, readOnlyRule(a.dir), reviewSite(a.dir), tail(findings, maxTailRunes), scopeRule(scope), runInCopy, textRule, repoRulesParagraph(a.repoRules, repoRuleReviewer), taskRules(a), base, stat, baseMovedRule(base), reviewerReport(a.exe, a.id)))
}

// readOnlyRule is the opening of every reviewer prompt: the role, the rules
// against writing to the worktree, and the site of the review.
func readOnlyRule(dir string) string {
	return "you are the read-only reviewer for this task. do NOT edit files, do NOT commit, and do NOT run git write commands (add, commit, reset, checkout, stash, merge, rebase, push). " + reviewSite(dir)
}

// runInCopy asks a reviewer to run the project in a copy of the worktree, not
// only to read the diff.
const runInCopy = `do not only read the diff. exercise what the request asks for by running the project: copy this worktree to a temporary directory outside it (for example git clone -q . "$TMPDIR/review-copy": a clone has its own .git, so git and anjir2 commands in it never reach this repository; a cp -R copy keeps this worktree's .git pointer and anjir2 refuses to run there) and run the project there: run the CLI, start the server and request it, run the build. set PYTHONDONTWRITEBYTECODE=1. never run anything that writes inside this worktree itself. say in the message what you ran and what it showed. a requirement of the request that you could not verify is named in the findings.`

// scopeRule is the scope sentence of a reviewer prompt.
func scopeRule(scope []string) string {
	if len(scope) == 0 {
		return "this task has no path scope."
	}
	return fmt.Sprintf("the scope of this task is: %s. any changed file outside that scope is a blocking finding.", scopeText(scope))
}

// keepRule names the task's own scratch folder to a reviewer: its TMPDIR, with
// the copy and the build of the project, goes when the review ends.
func keepRule(id string) string {
	return fmt.Sprintf(`your TMPDIR goes when this review ends. put a patch, a probe or a log that a later reader needs in "$TMPDIR/../%s": it stays until the task ends.`, id)
}

// reviewerReport is the end of every reviewer prompt: the report command, whose
// message starts with the verdict line, and the process rule.
func reviewerReport(exe, id string) string {
	return fmt.Sprintf("%s\n\nthen %s\nthe message lists the findings and its FIRST line is exactly VERDICT: OK or VERDICT: blocking: <reason>; do not leave the verdict line out. do not push; do not merge",
		keepRule(id), reportCommandRole(exe, id, "reviewer", "the two placeholder lines between the markers (the first line is the verdict: VERDICT: OK, or VERDICT: blocking: and the reason; then your findings)", reviewerBody))
}

// reviewFixPrompt asks the worker to fix the blocking findings of a review; it
// carries the tail of the reviewer's message, which ends with the verdict line.
func reviewFixPrompt(a agentPrompt, findings string) string {
	return fmt.Sprintf("%s\n\nan independent review of your work found blocking problems:\n\n%s\n\nfix them, then when done %s\n\ndo not push; do not merge%s",
		worktreeRule(a.dir), tail(findings, maxTailRunes), reportHow(a.exe, a.id, "<short summary>"), repoRulesParagraph(a.repoRules, repoRuleWriter))
}

// stallPrompt is sent to an agent the stall guard interrupted: its last
// command ran without output for a long time, so the prompt bans foreground
// long-running commands and asks for the report. It is the code-writer's
// resume: it repeats the worktree rule so the rest of the session is pinned to
// the worktree.
func stallPrompt(a agentPrompt) string {
	return stallPromptFor(a, false, "the task")
}

// stallPromptFor is the stall resume of a seat: the code-writer is sent back to
// its worktree and told to finish the task; a reader (the code-reviewer) is
// told to keep reading, keep writing nowhere, and to file its verdict. what
// names the completed work in the report sentence ("the task", "the review").
// A resumed reviewer keeps the verdict template: its report is still judged by
// its first VERDICT line.
func stallPromptFor(a agentPrompt, reader bool, what string) string {
	here, report := worktreeRule(a.dir), reportHow(a.exe, a.id, "<short summary>")
	if reader {
		here, report = readOnlyRule(a.dir), reviewerReport(a.exe, a.id)
	}
	return fmt.Sprintf("%s\n\nyour last command ran for a long time without output and was interrupted. do not start servers or other long running commands in the foreground: start them in the background with output to a file and stop them yourself. finish %s. %s",
		here, what, report)
}

// reportHow is the instruction that tells an agent how to hand in its message. The
// message goes through a heredoc whose marker is quoted, so the shell expands
// nothing in it: backticks, dollar signs and quotes in a free-text message are
// safe. (As an argument in double quotes, a backtick in a reviewer's message ran
// a build and swallowed the verdict line.)
func reportHow(exe, id, placeholder string) string {
	return reportCommand(exe, id, "the middle line with "+placeholder, placeholder)
}

// reviewerBody is the message template of a reviewer. The verdict is the first
// line, copied with the command, because reviewers that were only told to end
// with a verdict line forgot it (two of two in one benchmark run) while they
// copied the command template faithfully. The report keeps the head of a long
// message, so a first-line verdict also survives clipping.
const reviewerBody = "VERDICT: <OK, or blocking: reason>\n<your findings, under 1500 characters>"

// reportCommand builds the report instruction: what to replace, the command
// with body between the quoted markers, and the process rule.
func reportCommand(exe, id, replace, body string) string {
	return reportCommandRole(exe, id, "", replace, body)
}

// reportCommandRole is like reportCommand but adds --role when set.
func reportCommandRole(exe, id, role, replace, body string) string {
	roleFlag := ""
	if role != "" {
		roleFlag = "--role " + role + " "
	}
	return fmt.Sprintf("run this command, replacing %s and keeping both ANJIR_REPORT lines exactly as they are:\n%s report %s %s- <<'ANJIR_REPORT'\n%s\nANJIR_REPORT\n\n%s",
		replace, shellQuote(exe), id, roleFlag, body, processRule)
}

// processRule goes into every agent prompt. Benchmark runs lost their
// orchestrator because a reviewer ran pkill -f vite: the orchestrator command
// line contains the task text, and the task text mentions vite. Servers an
// agent starts must also be stopped by their real pid.
const processRule = "never kill processes by name or pattern (no pkill, killall, pgrep -f, or kill by command line): other agents and the orchestrator run on this machine and their command lines contain words like vite, tally or python. stop only a process you started yourself, by its own pid: start a server alone on a line ending in &, save its pid on the next line with SERVER_PID=$!, and stop it with kill $SERVER_PID before you finish."

// scopeText lists the scope paths for a prompt, comma separated.
func scopeText(scope []string) string {
	return strings.Join(scope, ", ")
}

// shellQuote quotes s as one POSIX shell word. Inside single quotes every
// character is literal; a single quote is written as: close the quote, a
// backslash, a quote, then reopen the quote.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// dispatchLine is the dispatch event line: who runs, on which pane.
func dispatchLine(r Request, pane string) string {
	who := r.Harness
	if r.Model != "" {
		who += "/" + r.Model
	}
	return fmt.Sprintf("worker %s pane %s", who, pane)
}

// tail returns the last at most n runes of s.
func tail(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[len(r)-n:])
}
