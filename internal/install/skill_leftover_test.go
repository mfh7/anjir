package install

import (
	"os"
	"strings"
	"testing"
)

// leftoverRulePhrases quote the leftover product rule sentences as manager.md
// holds them: the rule lead, the worktree category and the Rules carve-out.
var leftoverRulePhrases = []string{
	"Deleting your own leftovers needs no OK from the user; every other action the Rules section lists still needs it.",
	"the worktree and the `t/<n>-*` branch of a ticket that is closed or landed;",
	"except the own leftovers the Clean your own leftovers section allows",
}

// TestManagerSkillLeftoverRuleWithoutUserRules: the render built with no
// ~/.anjir2/rules.toml already carries the leftover rule.
func TestManagerSkillLeftoverRuleWithoutUserRules(t *testing.T) {
	skill := skillText(t)
	if !strings.Contains(skill, "No user rules apply to this seat.") {
		t.Fatal("the rules-file-less render is not the one this test proves: the skill carries a rules block")
	}
	for _, want := range leftoverRulePhrases {
		if !strings.Contains(skill, want) {
			t.Errorf("manager skill built without any user rules lacks %q", want)
		}
	}
}

// TestManagerSkillGoalRule: the manager skill tells the manager to record a
// work target as the goal, to open a question when the goal is blocked, and
// names the goal commands it may use.
func TestManagerSkillGoalRule(t *testing.T) {
	skill := skillText(t)
	for _, want := range []string{
		"When the user sets a work target, record it as the goal of the repository: `anjir2 goal set \"<target>\" --decision D-n`, with `--evidence \"<command>\" --accept \"<op> <number> [unit]\"` when a command can measure it.",
		"Never hold a target with a Stop hook that rejects the end of a turn.",
		"When `anjir2 goal show` says the goal is blocked, open one question for the user with `anjir2 decision add \"<question>\" --open`, and do not repeat the status.",
		"- `anjir2 goal set`, `anjir2 goal show`, `anjir2 goal check`, `anjir2 goal done`, `anjir2 goal clear` (`done` and `clear` need a decision of the user)",
	} {
		if !strings.Contains(skill, want) {
			t.Errorf("manager skill lacks %q", want)
		}
	}
}

// TestManagerSkillLeftoverRuleWrittenByInstall: anjir2 init installs no skill,
// so the fresh-repo proof runs the real Install and reads the SKILL.md it
// wrote, including the section heading.
func TestManagerSkillLeftoverRuleWrittenByInstall(t *testing.T) {
	d := fakeHome(t)
	repo := t.TempDir()
	if _, err := Install(d, Options{Names: []string{"claude"}, RepoRoot: repo}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	b, err := os.ReadFile(skillFile(d.Home, ".claude", "skills"))
	if err != nil {
		t.Fatalf("read written skill: %v", err)
	}
	s := string(b)
	for _, want := range append(leftoverRulePhrases, "## Clean your own leftovers") {
		if !strings.Contains(s, want) {
			t.Errorf("installed manager SKILL.md lacks %q", want)
		}
	}
}
