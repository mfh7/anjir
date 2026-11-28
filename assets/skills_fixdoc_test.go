package assets

import (
	"strings"
	"testing"
)

// TestManagerSkillForbidsBlockingMenu: no blocking question menu while a task
// runs or a wait mark holds, the menu allowed when nothing runs, and the rule
// sits after the sentence that sends a user question to an open decision.
func TestManagerSkillForbidsBlockingMenu(t *testing.T) {
	assertHasPhrases(t, "manager",
		"While a task runs or a wait mark holds, never open a blocking question menu (in Claude Code: AskUserQuestion; in another harness, its equivalent)",
		"and anjir2 refuses it then",
		"with every option and its pro and con and your recommendation",
		"When nothing runs, the menu is allowed.",
	)
	text := skillText(t, "manager")
	question := strings.Index(text, userQuestionSentence)
	rule := strings.Index(text, "While a task runs or a wait mark holds, never open a blocking question menu")
	if question < 0 || rule < 0 {
		t.Fatalf("manager skill lacks a sentence: question at %d, rule at %d", question, rule)
	}
	if rule < question {
		t.Errorf("the no-menu rule at %d comes before the user question sentence at %d", rule, question)
	}
}

// TestManagerSkillLandsByHandInBackground: a hand landing runs its test
// command in the background and commits only after it passed.
func TestManagerSkillLandsByHandInBackground(t *testing.T) {
	assertHasPhrases(t, "manager",
		"When you land by hand, run the test command as ONE command started in the background",
		"you commit only after it passed",
	)
}

// TestHandReadNeedsVerdictLine: a hand-read review report needs a VERDICT line,
// the manager sends it back once, and the code-reviewer knows the same rule.
func TestHandReadNeedsVerdictLine(t *testing.T) {
	assertHasPhrases(t, "manager",
		"is a verdict only when it holds a line that starts with `VERDICT: OK` or `VERDICT: blocking`",
		"send it back once",
	)
	assertHasPhrases(t, "code-reviewer",
		"A reply without a line that starts with `VERDICT: OK` or `VERDICT: blocking` is not a verdict",
	)
}

// TestManagerSkillBriefSizeCountsTests: a brief's size estimate counts the test
// lines too.
func TestManagerSkillBriefSizeCountsTests(t *testing.T) {
	assertHasPhrases(t, "manager",
		"at the test-to-code ratio of this project's recent landed tickets",
	)
}
