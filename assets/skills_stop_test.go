package assets

import (
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// The clauses of the GitHub #61 stop rule, quoted whole (state numbers and the
// fenced format block included) exactly as the manager skill holds them.
const (
	stopWakeLead       = `A WAKE is anything that brings the next turn to this pane on its own`
	stopResultWake     = `anjir2's own result line (see Results)`
	stopArchitectWake  = `the architect's answer that arrives in this pane (see Ask the architect first)`
	stopWaitBothCmds   = "a wait mark set with `anjir2 wait T-n \"<next step>\"` or `anjir2 wait --until HH:MM \"<step>\"` while a watchdog runs"
	stopHandLandWake   = "the exit of a background command this pane started itself, the hand-land test command included"
	stopWakeNotStop    = `Ending a turn with a wake pending is not stopping`
	stopD180Clause     = `Ending a turn with a wake pending is not stopping, and a turn that announces work does that work in the same turn (D-180).`
	stopDeadWatchdog   = "A wait mark whose repository runs no watchdog wakes nobody, so it is not a working wake"
	stopTicketActive   = `so it is not a working wake: with a ticket still active, go on in this turn`
	stopWatchRecover   = "go on in this turn, start the watchdog as the wait answer's warning line names, or treat the missing wake as the external failure of state 3"
	stopStatesClause   = "Stopping means staying silent with no working wake, and that is allowed only in these three independent states:"
	stopState1Clause   = "1. All clear, no wake needed: `anjir2 ls` shows no task of this repository in an active state (open, working, review or ready)."
	stopTestEventForm  = "A landed ticket shows `done` in `anjir2 show T-n` with its recorded test event there"
	stopHandLandForm   = "a ticket landed by hand verifies through the merge event that names its recorded reason"
	stopSpecForm       = "a spec-tier parent verifies when every one of its children shows `done`, and its children are the `anjir2 ls` rows whose title starts `[<parent>/<ticket>]`"
	stopStoppedForm    = "A ticket that ended `stopped` is finished but not landed: this state holds only when each one has become its own question to the user or is closed with a reason (see Results, items 4 and 5), and the report names each with that reason."
	stopNoRemember     = "A remembered result is not a check."
	stopState2Clause   = "2. The owner's decision: blocked on an answer only the user can give"
	stopOwnerCats      = "a requirement or goal question, an action the Rules section says needs the user's OK, or a change to a decision the user made"
	stopDecisionForm   = "Record it with `anjir2 decision add \"<question>\" --open`, name the decision in one sentence, and stop only what hangs on that answer: work that does not hang on it goes on in this turn first, as the open-question rule says."
	stopState3Clause   = "3. External failure: the same failing action outside this repository (a quota exhausted, a provider or service down, an unreachable network) was attempted once and then retried at least twice, and the stop message names all three attempts with their times and results."
	stopViolation      = "Outside these three states a stop is a violation."
	stopNotReasons     = `Waiting for a reply from another seat, "already reported", doubt about which route to take, and finishing one step are not stop reasons.`
	stopBeforeEndCheck = "Before ending a turn, check in this order: which tickets are still active (`anjir2 ls`), which next step can run in this turn, and if you still stop, which of the three states holds."
	stopManagerOnly    = `This rule is the manager's only: the code-writer, the code-reviewer and the doc seats stop when their own task's work is done and report it, as their skills say.`
	blockedFormatLead  = `When state 2 or 3 holds, the stop message carries the official blocked format, one line per part, each starting with its exact word:`
	blockedFenceBlock  = "```\nTERHALANG: <one sentence: the cause>\nBUTUH: <one sentence: the decision or access needed>\nSUDAH DICOBA: <what was tried, with each result>\n```"
	blockedWordsStand  = `The three words stand exactly as written; the sentence after each follows the message language rule.`
	blockedStageTwo    = "Nothing reads this format mechanically yet: the external watchdog idle check, the per-repo thresholds and retry counts, and the quota brake are stage 2 of this rule, a separate later run informed by #60."
)

// TestManagerSkillCarriesStopRule pins the wake definition, the three
// independent states with their verification forms, and the check sentences.
func TestManagerSkillCarriesStopRule(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	assertHasPhrases(t, "manager", stopWakeLead, stopResultWake, stopArchitectWake, stopWaitBothCmds, stopHandLandWake, stopWakeNotStop, stopD180Clause, stopDeadWatchdog, stopTicketActive, stopWatchRecover, stopStatesClause, stopState1Clause, stopTestEventForm, stopHandLandForm, stopSpecForm, stopStoppedForm, stopNoRemember, stopState2Clause, stopOwnerCats, stopDecisionForm, stopState3Clause, stopViolation, stopNotReasons, stopBeforeEndCheck, stopManagerOnly)
}

// TestManagerSkillCarriesBlockedFormat pins the blocked format text.
func TestManagerSkillCarriesBlockedFormat(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	assertHasPhrases(t, "manager", blockedFormatLead, blockedFenceBlock, blockedWordsStand, blockedStageTwo)
}
