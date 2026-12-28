package assets

import (
	"strings"
	"testing"
)

// TestSkillRefusesNamesWithoutASkill: the two seats without a skill and any
// other name, including a path, are refused.
func TestSkillRefusesNamesWithoutASkill(t *testing.T) {
	for _, name := range []string{"spec-writer", "plan-writer", "", "../x", "skills/../manager", oldManagerSeat} {
		if _, err := Skill(name); err == nil {
			t.Errorf("Skill(%q) succeeded, want a refusal", name)
		}
	}
}

// TestSkillFilesAreWellFormed: each embedded file starts with its frontmatter
// name, holds no tab character and ends with one newline.
func TestSkillFilesAreWellFormed(t *testing.T) {
	if len(Seats()) != 7 {
		t.Errorf("Seats() = %v, want seven seats", Seats())
	}
	for _, seat := range Seats() {
		text, err := Skill(seat)
		if err != nil {
			t.Fatalf("Skill(%q): %v", seat, err)
		}
		if !strings.HasPrefix(text, "---\nname: anjir2-") {
			t.Errorf("%s does not start with a frontmatter name: %.40q", seat, text)
		}
		if strings.Contains(text, "\t") {
			t.Errorf("%s holds a tab character", seat)
		}
		if !strings.HasSuffix(text, "\n") || strings.HasSuffix(text, "\n\n") {
			t.Errorf("%s does not end with exactly one newline", seat)
		}
	}
}

// TestFilesIsExported: the embedded filesystem is exported, so a caller can
// read a skill file without going through Skill.
func TestFilesIsExported(t *testing.T) {
	b, err := Files.ReadFile("skills/manager.md")
	if err != nil {
		t.Fatalf("Files.ReadFile: %v", err)
	}
	if !strings.Contains(string(b), "name: anjir2-manager") {
		t.Errorf("embedded manager skill looks wrong: %.60q", b)
	}
}

// skillText returns the text of a seat's skill, failing the test when there is none.
func skillText(t *testing.T, seat string) string {
	t.Helper()
	text, err := Skill(seat)
	if err != nil {
		t.Fatalf("Skill(%q): %v", seat, err)
	}
	return text
}

// assertHasPhrases fails for each phrase that the seat's skill does not contain.
func assertHasPhrases(t *testing.T, seat string, phrases ...string) {
	t.Helper()
	text := skillText(t, seat)
	for _, phrase := range phrases {
		if !strings.Contains(text, phrase) {
			t.Errorf("%s skill lacks %q", seat, phrase)
		}
	}
}

// TestManagerSkillNamesUserLanguageKey: the manager skill names the user
// language key and no longer the old first-message sentence.
func TestManagerSkillNamesUserLanguageKey(t *testing.T) {
	text := skillText(t, "manager")
	if !strings.Contains(text, "`[language] user`") {
		t.Error("manager skill lacks the [language] user key")
	}
	if strings.Contains(text, "Answer the user in the language of the user's first message of the session.") {
		t.Error("manager skill still holds the old first-message sentence")
	}
}

// TestManagerSkillNamesDelegate: the manager skill holds the delegate sentence
// whole.
func TestManagerSkillNamesDelegate(t *testing.T) {
	assertHasPhrases(t, "manager", "A decision someone else takes on the user's behalf is recorded --by delegate, with that person's words verbatim; --by user is only for the user's own words.")
}

// TestArchitectSkillHasDesignChecklist: the architect skill holds the five
// concrete blockers, the design notes and specs checklist and the strict path,
// and drops the old numbered list.
func TestArchitectSkillHasDesignChecklist(t *testing.T) {
	assertHasPhrases(t, "architect",
		"## Before OK on a design or brief",
		"a read-only judgment",
		"1. False claim:",
		"2. Unreachable test:",
		"3. Missing pin:",
		"4. Scope gap:",
		"5. Size cap:",
		"### Design notes and specs",
		"1. For every in-memory rebinding, what a restart or a continue restores",
		"2. Every OS or shell behaviour a design or test relies on",
		"3. Where a design runs steps in sequence (kill, list, remove, record)",
		"### Strict path: data, security, migration",
		"(1) Contract:",
		"(2) Boundaries:",
		"(3) Reach:",
		"(4) Ripple:",
		"(5) Pins:",
	)
	text := skillText(t, "architect")
	for _, old := range []string{
		"6. For every in-memory rebinding",
		"15. Exact diff",
		"16. Gap checks",
		"17. Review before OK",
		"item 17",
	} {
		if strings.Contains(text, old) {
			t.Errorf("architect skill still holds %q", old)
		}
	}
}

// TestArchitectSkillReadsFewDiffs: the architect reads a diff only for a
// security or data ticket, a ticket that deletes files, or after a blocking
// review; the skill names where the diff is and forbids writing a patch.
func TestArchitectSkillReadsFewDiffs(t *testing.T) {
	assertHasPhrases(t, "architect",
		"changes security or stored data",
		"deletes files by itself",
		"review gave a blocking verdict",
		"the push waits for your answer on the diff",
		"`git show <commit>`",
		"`git worktree list`",
		"`git status --short`",
		"never a patch or a diff block",
		"because then the code is written twice",
	)
	text := skillText(t, "architect")
	for _, old := range []string{
		"reads the diff of every ticket",
		"after a ticket reports, read its diff",
	} {
		if strings.Contains(text, old) {
			t.Errorf("architect skill still holds %q", old)
		}
	}
}

// TestScratchRuleIsInWriterAndReviewer: the code writer and the code reviewer
// keep scratch under $TMPDIR and keep the Go caches on the real ones.
func TestScratchRuleIsInWriterAndReviewer(t *testing.T) {
	for _, seat := range []string{"code-writer", "code-reviewer"} {
		assertHasPhrases(t, seat, "under $TMPDIR", "GOCACHE and GOMODCACHE")
	}
}

// TestWaitRuleIsInWriter: the code writer waits on the pid it started, and
// every wait has a timeout.
func TestWaitRuleIsInWriter(t *testing.T) {
	assertHasPhrases(t, "code-writer", "by its pid", "has a timeout")
}

// TestWaitRuleIsInManager: after a launch the manager ends its turn,
// waiting in the foreground is forbidden, and the only fallback is one
// background command.
func TestWaitRuleIsInManager(t *testing.T) {
	assertHasPhrases(t, "manager", "end the turn", "forbidden", "run_in_background")
}

// TestManagerSkillNamesRequiredTests: the manager names the tests a brief
// requires and passes them with --require-tests.
func TestManagerSkillNamesRequiredTests(t *testing.T) {
	assertHasPhrases(t, "manager", "--require-tests TestA,TestB", "name them in the brief")
}

// TestNoSkillRemovesScratchWithRmOfCommandSubstitution: no skill tells an agent
// to rm -rf a command substitution, which is how scratch copies were leaked.
func TestNoSkillRemovesScratchWithRmOfCommandSubstitution(t *testing.T) {
	for _, seat := range Seats() {
		if strings.Contains(skillText(t, seat), "rm -rf $(") {
			t.Errorf("%s skill tells the agent to rm -rf a command substitution", seat)
		}
	}
}

// TestTextAndCommentsSection: the code writer and the code reviewer each have
// one "Text and comments" section. It names the humanizer and antislop skills
// and says how the antislop mode question is answered in this seat.
func TestTextAndCommentsSection(t *testing.T) {
	for _, seat := range []string{"code-writer", "code-reviewer"} {
		if n := strings.Count(skillText(t, seat), "\n## Text and comments\n"); n != 1 {
			t.Errorf("%s skill has %d \"## Text and comments\" headings, want 1", seat, n)
		}
	}
	assertHasPhrases(t, "code-writer", "humanizer", "antislop-code", "do not install it", "Use antislop during for this session.")
	assertHasPhrases(t, "code-reviewer", "humanizer", "antislop-code", "Use antislop during for this session.", "do not announce the mode, the VERDICT line stays first, and go on", "(style)", "NON-blocking")
}

// TestTextAndCommentsInManagerAndArchitect: the manager and the architect
// each have one "Text and comments" section that names the humanizer and antislop
// skills and carries the session's antislop mode sentence. These seats write no
// code, so the section does not mention antislop-code.
func TestTextAndCommentsInManagerAndArchitect(t *testing.T) {
	for _, seat := range []string{"manager", "architect"} {
		if n := strings.Count(skillText(t, seat), "\n## Text and comments\n"); n != 1 {
			t.Errorf("%s skill has %d \"## Text and comments\" headings, want 1", seat, n)
		}
		assertHasPhrases(t, seat, "humanizer", "antislop", "Use antislop during for this session.")
	}
}

// TestDocSkillsPhrases: the doc-writer skill makes the humanizer mandatory and
// names the new reader; the doc-reviewer skill blocks a missing humanizer pass.
func TestDocSkillsPhrases(t *testing.T) {
	isolateHome(t)
	assertHasPhrases(t, "doc-writer", "new to the project", "No internal jargon", "milestone names, ticket codes, actor names", "Check every claim against the code", "short", "docs/", "The skill `humanizer` is required", "Say in your report", "no humanizer pass was done")
	if strings.Contains(skillText(t, "doc-writer"), "when it is available") {
		t.Error("doc-writer skill still makes the humanizer optional")
	}
	assertHasPhrases(t, "doc-writer", "`antislop-copywriting` and `humanizer` both on all the prose", "say so in your report", "Use antislop during for this session.")
	assertHasPhrases(t, "doc-reviewer", "Use antislop after for this session.", "numbered list", "`R-XX`", "NO file under `anti-slop/`", "the verdict is blocking")
	if strings.Contains(skillText(t, "doc-reviewer"), "Use antislop during") {
		t.Error("doc-reviewer skill still says antislop during")
	}
	assertHasPhrases(t, "doc-reviewer", "A humanizer pass", "Readability for a new reader", "Every claim against the code", "A missing humanizer is blocking", "VERDICT: blocking: humanizer pass not done", "do NOT edit files", "--role reviewer")
}

// TestBriefContractRuleInManagerAndArchitect: the manager names the five
// contract sections and the launch line that carries the whole brief text, and
// neither skill names the old brief sections.
func TestBriefContractRuleInManagerAndArchitect(t *testing.T) {
	assertHasPhrases(t, "manager",
		"`## Goal`",
		"`## Behaviour and boundaries`",
		"`## Scope`",
		"`## Required tests`",
		"`## Acceptance`",
		"`## Launch`",
		"`- TestName (new)`",
		"[files] tests",
		"`--new` as a comma list of the scope paths the task creates",
		"`anjir2 run --detach \"$(cat <absolute path of the brief file>)\"`",
		"The run takes the whole brief text as its task",
	)
	for _, seat := range []string{"manager", "architect"} {
		text := skillText(t, seat)
		for _, old := range []string{
			"## Brief questions",
			"## Gap checks",
			"ten questions",
			"ten answers",
			"_test.go",
		} {
			if strings.Contains(text, old) {
				t.Errorf("%s skill still holds %q", seat, old)
			}
		}
	}
}

// TestLaunchRuleInManagerAndArchitect: the manager launches without a new yes,
// and the architect's OK on a brief is the go-ahead.
func TestLaunchRuleInManagerAndArchitect(t *testing.T) {
	assertHasPhrases(t, "manager",
		"without a new yes from the user",
		"share no file",
		"with the architect's justification",
		"you decide a new ticket or a change of the order alone",
		"veto",
		"do not wait for an answer",
	)
	if strings.Contains(skillText(t, "manager"), "change the tier or stop; do not run") {
		t.Error("manager skill still makes a launch wait for a possible veto")
	}
	assertHasPhrases(t, "architect",
		"the manager launches it without asking the user",
		"never yours to justify",
	)
}

// TestDefectRuleInManagerAndArchitect: the manager skill says how to report a
// defect of anjir2 itself, and the architect skill says how it judges one.
func TestDefectRuleInManagerAndArchitect(t *testing.T) {
	assertHasPhrases(t, "manager",
		"## Product defects",
		"[defects]",
		"mfh7/anjir",
		"gh issue list --repo mfh7/anjir",
		"only after the user's yes",
		"no repository name, no local path",
		"take the issue path below instead",
	)
	assertHasPhrases(t, "architect", "reports a product defect of anjir2")
}

// oldManagerSeat is the name the manager seat had before its rename; no alias is kept.
const oldManagerSeat = "project" + "-manager"

// TestBriefQuestionsPinned: the six questions of a brief review, each one
// present in the embedded file, and the dropped failure-mode questions absent.
func TestBriefQuestionsPinned(t *testing.T) {
	text := BriefQuestions()
	for _, q := range []string{
		"1. Goal truth:",
		"2. Goal reach:",
		"3. Reach:",
		"4. Pins:",
		"5. Ripple:",
		"6. Is every path of the scope real,",
	} {
		if !strings.Contains(text, q) {
			t.Errorf("brief questions lack %q", q)
		}
	}
	if strings.Contains(text, "7. ") {
		t.Errorf("brief questions hold a seventh question")
	}
	for _, old := range []string{
		"A timeout:",
		"A crash halfway:",
		"Two runs at the same time:",
		"An oversized input:",
	} {
		if strings.Contains(text, old) {
			t.Errorf("brief questions still hold the dropped question %q", old)
		}
	}
}

// TestBriefAcceptedRisksNeedDecision: the brief reviewer does not block on a
// risk a recorded decision accepts, and the brief writer lists no other one.
func TestBriefAcceptedRisksNeedDecision(t *testing.T) {
	const want = "A risk the brief lists under \"Accepted risks\" with the recorded decision (D-n)\n" +
		"that accepts it is settled: mention it, do not block on it. It is still a gap\n" +
		"when the brief describes the risk falsely.\n"
	if !strings.Contains(BriefQuestions(), want) {
		t.Errorf("brief questions lack the accepted-risks rule:\n%s", want)
	}
	assertHasPhrases(t, "brief-writer",
		"only with the recorded decision (D-n) that accepts it",
		"one without a decision stays a gap",
	)
}

// TestBriefQuestionsScopeBlock: question 6 stays byte for byte as one block,
// because the flow names it as the scope question.
func TestBriefQuestionsScopeBlock(t *testing.T) {
	const q6 = "6. Is every path of the scope real, and does the scope cover what the brief asks?\n" +
		"   A new path needs its creation listed, and a file the brief changes needs to be\n" +
		"   in the scope. A task without a scope may change any path: this question does\n" +
		"   not apply to it.\n"
	if !strings.Contains(BriefQuestions(), q6) {
		t.Errorf("brief questions lack the exact question 6 block:\n%s", q6)
	}
}

// TestPiReceiverIsEmbedded: the delivery receiver travels in the binary, so
// install writes it without a copy on disk. The test file beside it stays out.
func TestPiReceiverIsEmbedded(t *testing.T) {
	text := string(PiReceiver)
	if !strings.Contains(text, "class DeliveryReceiver") {
		t.Errorf("PiReceiver holds no DeliveryReceiver: %.60q", text)
	}
	if strings.Contains(text, "node:test") {
		t.Error("PiReceiver holds the receiver's test file")
	}
	if !strings.HasSuffix(text, "\n") {
		t.Error("PiReceiver does not end with a newline")
	}
	for _, want := range []string{
		`pi.on("ui_prompt_start"`, `emit("herdr:blocked", { active: true, label: event.title })`,
		`pi.on("ui_prompt_end"`, `emit("herdr:blocked", { active: false })`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("PiReceiver does not report a Pi dialog to herdr: no %s", want)
		}
	}
}
