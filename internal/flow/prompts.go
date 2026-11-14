package flow

import (
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/plan"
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
}

// agentPrompt is the prompt plumbing of a task: the executable and the
// worktree an agent works in.
func (d Deps) agentPrompt(id, dir string) agentPrompt {
	return agentPrompt{exe: d.Exe, id: id, dir: dir}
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
const scratchRule = "your TMPDIR is this task's scratch folder: keep temporary copies there and do not delete anything there (no rm of your copies): anjir2 removes it when the task ends."

// textRule is the writer's text rule. The seat skills tell a writer to use
// humanizer and antislop-code, but a flow run reads only its launch prompt, and
// a fresh session that loads the antislop core skill would ask which mode to
// use and wait. So the prompt names the skills, forbids installing them, and
// makes the mode choice itself.
const textRule = "when the skills humanizer and antislop-code are available to you, use humanizer on the prose you write (docs, comments that are sentences, commit and report text) and antislop-code on code comments; do not install, download or ask for a skill; they never change the task, the scope or the tests, and the project's own style rules win. Use antislop during for this session. This is the session's explicit mode choice: do not ask which antislop mode to use and do not wait."

// reviewTextRule is the reviewer's text rule: the same skills, checked against
// the diff, with findings that never block. The verdict line stays first, so
// the reviewer does not announce the mode the antislop skill would announce.
const reviewTextRule = "when humanizer and antislop-code are available to you, check the diff against both: prose against humanizer, code comments against antislop-code. such findings are NON-blocking and marked (style) in the numbered list; do not install, download or ask for a skill; you stay read-only. Use antislop during for this session. This is the session's explicit mode choice: do not ask which antislop mode to use and do not wait; do not announce the mode, the VERDICT line stays first."

// firstRule is the seat's own text rule when it sets one, else the flow's fixed
// rule.
func firstRule(seatRule, fixed string) string {
	if seatRule != "" {
		return seatRule
	}
	return fixed
}

// workerPrompt is the prompt the worker is launched with: the code-writer
// profile, the worktree rule, the scratch rule, the user's request, the
// reporting instruction and the guard rails. The worker pastes the report line
// into a shell, so the executable path is POSIX-quoted.
func workerPrompt(profile, seatRule, userPrompt string, a agentPrompt, scope []string) string {
	rule := ""
	if len(scope) > 0 {
		rule = fmt.Sprintf("\n\nyou may change files only under these paths: %s. do not create or edit any other file; a change outside them is undone and counts against you.", scopeText(scope))
	}
	return seatSpec(profile, fmt.Sprintf("%s\n\n%s\n\n%s%s\n\n%s\n\nwhen done, %s\n\ndo not push; do not merge",
		worktreeRule(a.dir), scratchRule, userPrompt, rule, firstRule(seatRule, textRule), reportHow(a.exe, a.id, "<short summary>")))
}

// specPrompt is the spec-writer's launch prompt: the seat profile, the
// worktree rule, the request, the scope rule, the instruction to write only
// .anjir-plan/spec.md, the reporting instruction and the guard rails. The spec
// is short and for the model: it never asks the user anything.
func specPrompt(profile, userPrompt string, a agentPrompt, scope []string) string {
	return seatSpec(profile, fmt.Sprintf(`%s

%s

%s

you are the spec-writer of this task. write a SHORT spec for the model, not a document for a user: no questions to the user, no approval, no waiting.

write the spec as one markdown file at %s, and change nothing else in this worktree: every change outside %s/ stops the task. do not commit. the spec holds: the requirement and the goal as the request gives them, each goal mapped to an acceptance check, the design decisions, the risks, and the work split.%s

%s

when done, %s

do not push; do not merge`,
		worktreeRule(a.dir), scratchRule, userPrompt, specPromptPath, planDir, specScopeRule(scope), textRule, reportHow(a.exe, a.id, "<short summary>")))
}

// planPrompt is the plan-writer's launch prompt: the seat profile, the
// worktree rule, the request, the scope rule, the instruction to read the spec
// and write only .anjir-plan/tickets.toml in the format of internal/plan, the
// reporting instruction and the guard rails. The format text is the package's
// own Format constant, so the prompt cannot drift from Parse.
func planPrompt(profile, userPrompt string, a agentPrompt, scope []string) string {
	return seatSpec(profile, fmt.Sprintf(`%s

%s

%s

you are the plan-writer of this task. read %s and the code in this worktree, then write the plan as one file at %s, and change nothing else in this worktree: every change outside %s/ stops the task. do not commit.

the format of the plan:

%s

at most 12 tickets, each small enough for one session. tier is one-shot unless the ticket touches several modules, a public interface, data or security: then reviewed. add blocks edges only where an order is really needed. if ticket B uses what ticket A builds, ticket A writes blocks = ["B"] and B has no blocks line; blocks lists the tickets that must wait for this ticket, never the tickets this one waits for. a test_cmd is an extra check only, never a replacement of the project's own test command.%s

%s

when done, %s

do not push; do not merge`,
		worktreeRule(a.dir), scratchRule, userPrompt, specPromptPath, planPromptPath, planDir, plan.Format, specScopeRule(scope), textRule, reportHow(a.exe, a.id, "<short summary>")))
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
		b.WriteString("\nrestore each of them, do not change other files, then commit.\n\n")
		if len(g.held) > 0 {
			fmt.Fprintf(&b, "%s belong to the %s seat, so this task never changes them: list the document changes the task needs in your report, for a ticket of that seat.\n\n", strings.Join(g.held, ", "), strings.Join(g.owners, " and "))
		}
	}
	fmt.Fprintf(&b, "fix the problems above, then when done %s\n\ndo not push; do not merge",
		reportHow(a.exe, a.id, "<short summary>"))
	return b.String()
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
func reviewerPrompt(profile, seatRule, request string, a agentPrompt, base string, scope []string, stat string) string {
	return seatSpec(profile, fmt.Sprintf("%s\n\n%s review the diff of this worktree branch against %s (git diff %s...HEAD) for bugs against the request above.\n%s\n\n%s\n\ndiffstat against %s:\n%s\n\n%s\n\n%s\n\n%s\n\n%s\n\n%s",
		request, readOnlyRule(a.dir), base, base, reviewSite(a.dir), scopeRule(scope), base, stat, baseMovedRule(base), runInCopy, firstRule(seatRule, reviewTextRule), scratchRule, reviewerReport(a.exe, a.id)))
}

// verifyPrompt is the verification round's launch prompt: the code-reviewer
// profile, the site of the review, the request, the read-only rules, the scope
// and diffstat, and the blocking findings of the first review (tail-limited).
// The reviewer checks only whether each finding is really fixed, by running the
// project, and that the fix broke nothing else. It ends with the same report
// instruction as the review.
func verifyPrompt(profile, seatRule, request string, a agentPrompt, base string, scope []string, stat, findings string) string {
	return seatSpec(profile, fmt.Sprintf(`%s

%s

%s

this is the verification of a fix. an independent review of this work found the blocking problems below, and the worker has fixed them. the findings, the tail of that review's message:

%s

check ONLY two things: whether each blocking finding above is really fixed, and whether the fix broke anything else. do not review the rest of the diff again. verify each fix by running the project, not by reading the diff. any finding that is not fixed is a blocking finding.

%s

%s

%s

%s

diffstat against %s:
%s

%s

%s`,
		request, readOnlyRule(a.dir), reviewSite(a.dir), tail(findings, maxTailRunes), scopeRule(scope), runInCopy, firstRule(seatRule, reviewTextRule), scratchRule, base, stat, baseMovedRule(base), reviewerReport(a.exe, a.id)))
}

// readOnlyRule is the opening of every reviewer prompt: the role, the rules
// against writing to the worktree, and the site of the review.
func readOnlyRule(dir string) string {
	return "you are the read-only reviewer for this task. do NOT edit files, do NOT commit, and do NOT run git write commands (add, commit, reset, checkout, stash, merge, rebase, push). " + reviewSite(dir)
}

// runInCopy asks a reviewer to run the project in a copy of the worktree, not
// only to read the diff.
const runInCopy = `do not only read the diff. exercise what the request asks for by running the project: copy this worktree to a temporary directory outside it (for example cp -R . "$TMPDIR/review-copy") and run the project there: run the CLI, start the server and request it, run the build. set PYTHONDONTWRITEBYTECODE=1. never run anything that writes inside this worktree itself. say in the message what you ran and what it showed. a requirement of the request that you could not verify is named in the findings.`

// scopeRule is the scope sentence of a reviewer prompt.
func scopeRule(scope []string) string {
	if len(scope) == 0 {
		return "this task has no path scope."
	}
	return fmt.Sprintf("the scope of this task is: %s. any changed file outside that scope is a blocking finding.", scopeText(scope))
}

// reviewerReport is the end of every reviewer prompt: the report command, whose
// message starts with the verdict line, and the process rule.
func reviewerReport(exe, id string) string {
	return fmt.Sprintf("then %s\nthe message lists the findings and its FIRST line is exactly VERDICT: OK or VERDICT: blocking: <reason>; do not leave the verdict line out. do not push; do not merge",
		reportCommandRole(exe, id, "reviewer", "the two placeholder lines between the markers (the first line is the verdict: VERDICT: OK, or VERDICT: blocking: and the reason; then your findings)", reviewerBody))
}

// reviewFixPrompt asks the worker to fix the blocking findings of a review; it
// carries the tail of the reviewer's message, which ends with the verdict line.
func reviewFixPrompt(a agentPrompt, findings string) string {
	return fmt.Sprintf("%s\n\nan independent review of your work found blocking problems:\n\n%s\n\nfix them, then when done %s\n\ndo not push; do not merge",
		worktreeRule(a.dir), tail(findings, maxTailRunes), reportHow(a.exe, a.id, "<short summary>"))
}

// stallPrompt is sent to an agent the stall guard interrupted: its last
// command ran without output for a long time, so the prompt bans foreground
// long-running commands and asks for the report. It is the code-writer's
// resume: it repeats the worktree rule so the rest of the session is pinned to
// the worktree.
func stallPrompt(a agentPrompt) string {
	return stallPromptFor(a, seatWriter, "the task")
}

// stallPromptFor is the stall resume of a seat: the code-writer is sent back to
// its worktree and told to finish the task; a reader (the code-reviewer) is
// told to keep reading, keep writing nowhere, and to file its verdict. what
// names the completed work in the report sentence ("the task", "the review").
// A resumed reviewer keeps the verdict template: its report is still judged by
// its first VERDICT line.
func stallPromptFor(a agentPrompt, seat, what string) string {
	here, report := worktreeRule(a.dir), reportHow(a.exe, a.id, "<short summary>")
	if seat == seatReviewer {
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
