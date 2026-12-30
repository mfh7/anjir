package assets

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// The clauses of the leftover product rule (GitHub #45, stage 1 of D-2854),
// quoted whole exactly as the manager skill holds them.
const (
	leftLead        = "Deleting your own leftovers needs no OK from the user; every other action the Rules section lists still needs it. Your own leftovers are, each one tied to a ticket or a run of this repository:"
	leftWorktreeCat = "- the worktree and the `t/<n>-*` branch of a ticket that is closed or landed;"
	leftScratchCat  = "- the scratch folder and the log of a finished task;"
	leftBriefCat    = "- the scratch folder, worktree, branch and log a brief check left behind;"
	leftTempCat     = "- your own test temp dirs;"
	leftOrphanCat   = "- the orphan processes of your closed tickets, stopped only by a pid verified from its command line to name that task."
	leftProvable    = "Own means provable: the ledger, the task id, or the name the id gives a folder, branch or process marks it as yours; what you cannot prove is not yours and keeps needing the user's OK."
	leftRails       = "Safety rails: delete only under the repository's anjir2 worktrees directory (default `~/.anjir2/worktrees/`) and the task and log roots anjir2 names, never an arbitrary path; report what you deleted in one line afterwards. `anjir2 clean` closes finished panes and removes the scratch folders of finished tasks with its own checks, so prefer it where it covers the case."
	leftBounds      = "Global caches are not leftovers: this rule neither widens nor narrows any other rule about trimming them. Never touch another repository's work, another seat's files, or work you did not create. Never kill by name or pattern: the verified-pid rule of the Rules section stands."
	leftRulesCarve  = "A force push, a PR merge, a tag or release, making a repository public, an install and a remote still need the user's OK; a branch or tag delete and deleting files or worktrees do too, except the own leftovers the Clean your own leftovers section allows."
)

// The two paragraphs of the rule as each worker skill holds them.
const (
	leftWorkerLead     = "At the end of your task you may remove, without asking the user, the temporary copies, fake homes and test temp dirs of finished tasks, and your own test temp dirs, under $TMPDIR, but not the current task's own scratch folder (TMPDIR): anjir2 removes it when the task ends. Name what you removed in your report; leave the scratch folder itself to anjir2, so you do not rm it yourself."
	leftWorkerBoundary = "Own means provable: only what this task of yours or your finished tasks created; never another seat's files, never another repository, never a global cache. Never rm -rf a path you cannot prove is your own, and never kill a process by name or pattern: stop only a process you started yourself, by its own pid."
)

// TestManagerSkillCarriesLeftoverRule pins the manager leftover section clause
// by clause and the carve-out added to its Rules bullet.
func TestManagerSkillCarriesLeftoverRule(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	assertHasPhrases(t, "manager", leftLead, leftWorktreeCat, leftScratchCat, leftBriefCat, leftTempCat, leftOrphanCat, leftProvable, leftRails, leftBounds, leftRulesCarve)
	for _, clause := range []string{"a branch or tag delete", "deleting files or worktrees"} {
		if !strings.Contains(leftRulesCarve, clause) {
			t.Errorf("manager Rules carve-out lacks the clause %q", clause)
		}
	}
	if n := strings.Count(skillText(t, "manager"), "\n## Clean your own leftovers\n"); n != 1 {
		t.Errorf("manager skill has %d \"## Clean your own leftovers\" headings, want 1", n)
	}
}

// TestWorkerSkillsCarryLeftoverRule pins the compact leftover rule in each
// worker skill.
func TestWorkerSkillsCarryLeftoverRule(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	for _, seat := range []string{"code-writer", "code-reviewer", "doc-writer", "doc-reviewer"} {
		assertHasPhrases(t, seat, leftWorkerLead, leftWorkerBoundary)
		if n := strings.Count(skillText(t, seat), "\n## Clean your own leftovers\n"); n != 1 {
			t.Errorf("%s skill has %d \"## Clean your own leftovers\" headings, want 1", seat, n)
		}
	}
}
