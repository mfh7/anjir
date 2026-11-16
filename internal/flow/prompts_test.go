package flow

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// worktreeWithSpace is the worktree the prompt tests use: a path with a space
// in it, so a prompt must carry it whole and not as several shell words.
const worktreeWithSpace = "/tmp/anjir worktrees/T-7"

// promptAgent is the prompt plumbing of a task under test.
func promptAgent(exe, id string) agentPrompt {
	return agentPrompt{exe: exe, id: id, dir: worktreeWithSpace}
}

// The report instruction hands the agent's free text to the shell. The text of
// a reviewer is full of backticks, dollar signs and quotes, and as an argument in
// double quotes it was executed (a backtick build ran inside the report and the
// verdict line was lost). The heredoc form must deliver any text unchanged.
func TestReportInstructionDeliversHostileTextUnchanged(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "got.txt")
	marker := filepath.Join(dir, "pwned")
	// A stub "anjir2" that stores what arrives on stdin and what the arguments were.
	exe := filepath.Join(dir, "anjir2 with space")
	stub := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"" + out + ".args\"\ncat > \"" + out + "\"\n"
	if err := os.WriteFile(exe, []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	hostile := "- **build**: `touch " + marker + "` passes, $(touch " + marker + ") and ${HOME} and \"quotes\" and 'single'\n" +
		"backslash \\ and ANJIR_REPORT inside a word\n" +
		"VERDICT: OK"

	for name, prompt := range map[string]string{
		"worker":       workerPrompt("", textRule, "do x", promptAgent(exe, "T-7"), nil),
		"fix":          fixPrompt(promptAgent(exe, "T-7"), "main", nil, gate{}),
		"reviewer":     reviewerPrompt("", reviewTextRule, "do x", promptAgent(exe, "T-7"), "main", nil, "a | 1 +"),
		"verify":       verifyPrompt("", reviewTextRule, "do x", promptAgent(exe, "T-7"), "main", nil, "a | 1 +", "found a bug"),
		"reviewfix":    reviewFixPrompt(promptAgent(exe, "T-7"), "found a bug"),
		"stall":        stallPrompt(promptAgent(exe, "T-7")),
		"review-stall": stallPromptFor(promptAgent(exe, "T-7"), true, "the review"),
	} {
		cmd := commandIn(t, prompt)
		cmd = strings.Replace(cmd, "\n<short summary>\n", "\n"+hostile+"\n", 1)
		cmd = strings.Replace(cmd, "\n"+reviewerBody+"\n", "\n"+hostile+"\n", 1)
		if !strings.Contains(cmd, hostile) {
			t.Fatalf("%s: the placeholder line was not found in the command:\n%s", name, cmd)
		}
		_ = os.Remove(out)
		// The report command is a child process: it gets the guarded
		// environment, so a prompt that names the real binary cannot reach the
		// real herdr or a ledger outside the temp directory.
		sh := exec.Command("sh", "-c", cmd)
		sh.Env = testenv.Env(t, dir)
		if b, err := sh.CombinedOutput(); err != nil {
			t.Fatalf("%s: running the report command: %v\n%s", name, err, b)
		}
		got, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("%s: the stub got no stdin: %v", name, err)
		}
		if string(got) != hostile+"\n" {
			t.Errorf("%s: stdin = %q, want the text unchanged %q", name, got, hostile+"\n")
		}
		args, _ := os.ReadFile(out + ".args")
		wantArgs := "report\nT-7\n-\n"
		if name == "reviewer" || name == "verify" || name == "review-stall" {
			wantArgs = "report\nT-7\n--role\nreviewer\n-\n"
		}
		if string(args) != wantArgs {
			t.Errorf("%s: arguments = %q, want %q", name, args, wantArgs)
		}
		if _, err := os.Stat(marker); err == nil {
			t.Fatalf("%s: the shell executed text from the message (marker file exists)", name)
		}
	}
}

// commandIn returns the shell command (from the quoted executable to the
// closing marker) inside a prompt.
func commandIn(t *testing.T, prompt string) string {
	t.Helper()
	i := strings.Index(prompt, "\n"+"'")
	start := -1
	for _, cand := range []string{"exactly as they are:\n"} {
		if j := strings.Index(prompt, cand); j >= 0 {
			start = j + len(cand)
		}
	}
	if i < 0 || start < 0 {
		t.Fatalf("no report command in the prompt:\n%s", prompt)
	}
	end := strings.Index(prompt[start:], "\nANJIR_REPORT")
	if end < 0 {
		t.Fatalf("no closing marker in the prompt:\n%s", prompt)
	}
	return prompt[start : start+end+len("\nANJIR_REPORT")]
}

// Every prompt that asks for a report also carries the process rule: a reviewer
// that ran pkill -f vite killed the orchestrator whose command line mentioned
// vite, and servers started with "cmd &; kill $!" outlived their reviewer.
func TestEveryReportingPromptCarriesTheProcessRule(t *testing.T) {
	for name, prompt := range map[string]string{
		"worker":       workerPrompt("", textRule, "do x", promptAgent("/bin/anjir2", "T-7"), nil),
		"fix":          fixPrompt(promptAgent("/bin/anjir2", "T-7"), "main", nil, gate{}),
		"reviewer":     reviewerPrompt("", reviewTextRule, "do x", promptAgent("/bin/anjir2", "T-7"), "main", nil, "a | 1 +"),
		"verify":       verifyPrompt("", reviewTextRule, "do x", promptAgent("/bin/anjir2", "T-7"), "main", nil, "a | 1 +", "found a bug"),
		"reviewfix":    reviewFixPrompt(promptAgent("/bin/anjir2", "T-7"), "found a bug"),
		"stall":        stallPrompt(promptAgent("/bin/anjir2", "T-7")),
		"review-stall": stallPromptFor(promptAgent("/bin/anjir2", "T-7"), true, "the review"),
	} {
		for _, want := range []string{"never kill processes by name or pattern", "pkill", "SERVER_PID=$!"} {
			if !strings.Contains(prompt, want) {
				t.Errorf("%s prompt lacks %q", name, want)
			}
		}
	}
}

// A reviewer copies a template whose first line is the verdict; it is told to stay short.
func TestReviewerPromptAsksForAShortMessageStartingWithTheVerdict(t *testing.T) {
	p := reviewerPrompt("", reviewTextRule, "do x", promptAgent("/bin/anjir2", "T-7"), "main", nil, "a | 1 +")
	for _, want := range []string{"under 1500 characters", "FIRST line", "VERDICT: <OK, or blocking: reason>"} {
		if !strings.Contains(p, want) {
			t.Errorf("reviewer prompt lacks %q", want)
		}
	}
}

// The copy command in the reviewer prompt is plain shell, without stray backslashes.
func TestReviewerPromptCopyExampleHasNoEscapedQuotes(t *testing.T) {
	p := reviewerPrompt("", reviewTextRule, "do x", promptAgent("/bin/anjir2", "T-7"), "main", nil, "a | 1 +")
	if strings.Contains(p, `\"`) {
		t.Errorf("the prompt contains an escaped quote:\n%s", p)
	}
	if !strings.Contains(p, `git clone -q . "$TMPDIR/review-copy"`) {
		t.Errorf("the prompt lacks the plain copy example")
	}
	if strings.Contains(p, `cp -R . "$TMPDIR/review-copy"`) {
		t.Errorf("the prompt still has the cp -R copy example")
	}
}

// Parallel tasks land on the base while others are reviewed. Both reviewer
// prompts name the diff that belongs to the task and forbid judging it by the
// moved tip of the base: a verification that did so blocked a correct backend
// because the frontend task had landed meanwhile.
func TestReviewPromptsSayTheBaseMayHaveMoved(t *testing.T) {
	for name, p := range map[string]string{
		"reviewer": reviewerPrompt("", reviewTextRule, "do x", promptAgent("/bin/anjir2", "T-7"), "main", nil, "a | 1 +"),
		"verify":   verifyPrompt("", reviewTextRule, "do x", promptAgent("/bin/anjir2", "T-7"), "main", nil, "a | 1 +", "found a bug"),
	} {
		for _, want := range []string{
			"the branch main may have moved while this task ran",
			"git diff main...HEAD",
			"never judge the task by git diff main or git diff main HEAD",
			"landed by another task: ignore it",
		} {
			if !strings.Contains(p, want) {
				t.Errorf("%s prompt lacks %q", name, want)
			}
		}
	}
}

// TestSeatProfileOpensEveryAgentPrompt checks that the writer prompt opens with
// the code-writer profile, and the reviewer and verification prompts with the
// code-reviewer profile, before the read-only rule. An empty profile leaves the
// prompt as it was.
func TestSeatProfileOpensEveryAgentPrompt(t *testing.T) {
	const writer = "WRITER-PROFILE"
	const reviewer = "REVIEWER-PROFILE"
	a := promptAgent("/bin/anjir2", "T-7")
	w := workerPrompt(writer, textRule, "do x", a, nil)
	if !strings.HasPrefix(w, writer+"\n\n"+worktreeRule(a.dir)+"\n\n"+scratchRule+"\n\ndo x") {
		t.Errorf("worker prompt does not open with the writer profile and the worktree rule before the request: %q", w[:min(len(w), 120)])
	}
	r := reviewerPrompt(reviewer, reviewTextRule, "do x", a, "main", nil, "a | 1 +")
	if !strings.HasPrefix(r, reviewer+"\n\ndo x\n\n"+readOnlyRule(a.dir)) {
		t.Errorf("reviewer prompt does not open with the reviewer profile before the read-only rule: %q", r[:min(len(r), 60)])
	}
	v := verifyPrompt(reviewer, reviewTextRule, "do x", a, "main", nil, "a | 1 +", "found a bug")
	if !strings.HasPrefix(v, reviewer+"\n\ndo x\n\n"+readOnlyRule(a.dir)) {
		t.Errorf("verification prompt does not open with the reviewer profile before the read-only rule: %q", v[:min(len(v), 60)])
	}
	if got := workerPrompt("", textRule, "do x", a, nil); !strings.HasPrefix(got, worktreeRule(a.dir)+"\n\n"+scratchRule+"\n\ndo x") {
		t.Errorf("worker prompt without a profile does not open with the worktree rule and the request: %q", got[:min(len(got), 60)])
	}
}

// wantWorktreeRule is the writer's rule written out in full, independent of
// worktreeRule's code: a change to the production sentence (allowing a cd
// elsewhere, say) must fail this test.
const wantWorktreeRule = "your working directory is " + worktreeWithSpace + ". Work ONLY there: run every command with that directory as the current directory; never cd to another directory of this repository (reading files elsewhere is fine) and never write outside it."

// wantReviewSite is what a reader is told about its place, written out in full.
const wantReviewSite = "the review happens in " + worktreeWithSpace + ". read that worktree freely, but copy it to a temporary directory to run the project, and never write in " + worktreeWithSpace + " or in any other checkout of this repository."

// Every prompt that goes to the code-writer names its worktree and pins every
// command to it, near the start. A worker once edited the main checkout
// instead of its worktree because its brief named the main checkout by
// absolute path.
func TestWriterPromptsNameTheirWorktree(t *testing.T) {
	a := promptAgent("/bin/anjir2", "T-7")
	if got := worktreeRule(a.dir); got != wantWorktreeRule {
		t.Fatalf("worktreeRule = %q, want %q", got, wantWorktreeRule)
	}
	for name, p := range map[string]string{
		"worker":    workerPrompt("", textRule, "do x", a, nil),
		"fix":       fixPrompt(a, "main", nil, gate{testErr: errors.New("boom")}),
		"reviewfix": reviewFixPrompt(a, "found a bug"),
		"stall":     stallPrompt(a),
	} {
		if !strings.Contains(p, worktreeWithSpace) {
			t.Errorf("%s prompt does not name the worktree %q: %q", name, a.dir, p)
		}
		if !strings.Contains(p, wantWorktreeRule) {
			t.Errorf("%s prompt does not carry the worktree rule: %q", name, p)
		}
		// Near the start: before the report instruction.
		if strings.Index(p, wantWorktreeRule) > strings.Index(p, "ANJIR_REPORT") {
			t.Errorf("%s prompt states the worktree rule only after the report instruction: %q", name, p)
		}
		// A writer is never given the reader's run-in-a-copy, write-nowhere
		// instruction in place of its own rule.
		if strings.Contains(p, "the review happens in") {
			t.Errorf("%s prompt carries the reviewer's site rule: %q", name, p)
		}
	}
	if p := workerPrompt("", textRule, "do x", a, nil); !strings.HasPrefix(p, wantWorktreeRule+"\n\n"+scratchRule+"\n\ndo x") {
		t.Errorf("the launch prompt does not open with the worktree rule: %q", p[:min(len(p), 80)])
	}
}

// A stalled reviewer is resumed with the reviewer's rules: the read-only and
// run-in-a-copy site stays in force, because the writer's rule would allow
// writing in the worktree the review must not touch.
func TestStalledReviewerIsResumedReadOnly(t *testing.T) {
	a := promptAgent("/bin/anjir2", "T-7")
	if got := readOnlyRule(a.dir); !strings.Contains(got, wantReviewSite) {
		t.Fatalf("readOnlyRule = %q, want it to carry %q", got, wantReviewSite)
	}
	p := stallPromptFor(a, true, "the review")
	for _, want := range []string{
		"you are the read-only reviewer",
		"do NOT edit files",
		wantReviewSite,
		"finish the review",
		"VERDICT: <OK, or blocking: reason>",
		"ANJIR_REPORT",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("reviewer stall prompt lacks %q: %q", want, p)
		}
	}
	for _, bad := range []string{"Work ONLY there", "never write outside it", "never cd to another directory of this repository", "your working directory is"} {
		if strings.Contains(p, bad) {
			t.Errorf("reviewer stall prompt carries the writer's rule %q: %q", bad, p)
		}
	}
	// The writer's own resume keeps its rule and gains no reader's permission
	// to only read.
	w := stallPromptFor(a, false, "the task")
	if !strings.Contains(w, wantWorktreeRule) || !strings.Contains(w, "finish the task") {
		t.Errorf("writer stall prompt lost the worktree rule: %q", w)
	}
	if strings.Contains(w, "the review happens in") {
		t.Errorf("writer stall prompt carries the reviewer's site rule: %q", w)
	}
	if !strings.HasPrefix(p, "you are the read-only reviewer") || !strings.HasPrefix(w, "your working directory is") {
		t.Errorf("the resume prompts do not open with their seat's rule:\nreviewer: %q\nwriter: %q", p, w)
	}
}

// A writer that runs with an empty seat is resumed as a writer: the zero value
// of watched must never turn into a reviewer's resume.
func TestStalledWriterWithoutASeatIsResumedAsWriter(t *testing.T) {
	p := (watched{id: "T-7", dir: worktreeWithSpace}).resumePrompt(Deps{Exe: "/bin/anjir2"})
	if !strings.Contains(p, wantWorktreeRule) || strings.Contains(p, "you are the read-only reviewer") {
		t.Fatalf("resume of an unset seat = %q", p)
	}
}

// A reviewer reads the worktree, runs its copy in a temporary directory and
// writes in neither place. Both reviewer prompts say so and name the worktree.
func TestReviewerPromptsForbidWritingInTheWorktree(t *testing.T) {
	a := promptAgent("/bin/anjir2", "T-7")
	for name, p := range map[string]string{
		"reviewer": reviewerPrompt("", reviewTextRule, "do x", a, "main", nil, "a | 1 +"),
		"verify":   verifyPrompt("", reviewTextRule, "do x", a, "main", nil, "a | 1 +", "found a bug"),
	} {
		for _, want := range []string{
			"the review happens in " + worktreeWithSpace,
			"copy it to a temporary directory to run the project",
			"never write in " + worktreeWithSpace + " or in any other checkout of this repository",
		} {
			if !strings.Contains(p, want) {
				t.Errorf("%s prompt lacks %q", name, want)
			}
		}
		if !strings.Contains(p, wantReviewSite) {
			t.Errorf("%s prompt does not carry the reviewer site rule", name)
		}
		if strings.Contains(p, "Work ONLY there") {
			t.Errorf("%s prompt carries the writer's worktree rule: %q", name, p)
		}
	}
}

// A reader's prompt must never carry the writer's permission to write: the
// stall resume of a reviewer keeps the reader's rules and the verdict template.
func TestReviewStallResumePromptCarriesTheReaderRules(t *testing.T) {
	p := stallPromptFor(promptAgent("/bin/anjir2", "T-7"), true, "the review")
	for _, want := range []string{
		"you are the read-only reviewer",
		"the review happens in " + worktreeWithSpace,
		"copy it to a temporary directory to run the project",
		"never write in " + worktreeWithSpace + " or in any other checkout of this repository",
		"VERDICT: <OK, or blocking: reason>",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("reviewer resume prompt lacks %q", want)
		}
	}
}

// The writer's resume is never substituted for a reader's: it carries the
// worktree rule and none of the reader's rules.
func TestWriterStallResumePromptIsNotTheReviewerOne(t *testing.T) {
	p := stallPromptFor(promptAgent("/bin/anjir2", "T-7"), false, "the task")
	if !strings.Contains(p, wantWorktreeRule) {
		t.Errorf("writer resume prompt lacks the worktree rule: %q", p)
	}
	if strings.Contains(p, "read-only reviewer") || strings.Contains(p, "the review happens in") {
		t.Errorf("writer resume prompt carries the reviewer's rules: %q", p)
	}
}

// The plan-writer prompt must state the direction of blocks edges clearly:
// blocks lists the tickets that must wait for this ticket, not the tickets
// this one waits for. A spec run (T-5) failed because the model wrote the
// blocks edge backwards: clamp, which uses Max, got blocks = ["max-function"],
// so clamp ran first.
func TestPlanPromptStatesBlocksEdgeDirection(t *testing.T) {
	p := planPrompt("plan-writer", "", textRule, "do x", promptAgent("/bin/anjir2", "T-7"), nil)
	want := `ticket A writes blocks = ["B"] and B has no blocks line`
	if !strings.Contains(p, want) {
		t.Errorf("plan prompt lacks %q:\n%s", want, p)
	}
}

// wantScratchRule is the scratch sentence written out in full, independent of
// scratchRule: a change to the production sentence must fail this test.
const wantScratchRule = "your TMPDIR is this task's scratch folder: keep temporary copies there and do not delete anything there (no rm of your copies): anjir2 removes it when the task ends."

// A flow-launched agent never reads the seat skills, so its launch prompt must
// tell it where its scratch copies go and that nothing there is deleted by it.
func TestScratchRuleIsTheWrittenSentence(t *testing.T) {
	if scratchRule != wantScratchRule {
		t.Fatalf("scratchRule = %q, want %q", scratchRule, wantScratchRule)
	}
	for _, want := range []string{"TMPDIR", "do not delete anything there"} {
		if !strings.Contains(scratchRule, want) {
			t.Errorf("scratchRule lacks %q", want)
		}
	}
}

// The worker's launch prompt carries the scratch rule exactly once, after the
// worktree rule and before the request.
func TestWorkerPromptCarriesTheScratchRuleOnce(t *testing.T) {
	a := promptAgent("/bin/anjir2", "T-7")
	p := workerPrompt("", textRule, "do x", a, nil)
	if n := strings.Count(p, scratchRule); n != 1 {
		t.Fatalf("worker prompt carries the scratch rule %d times, want 1: %q", n, p)
	}
	if strings.Index(p, wantWorktreeRule) > strings.Index(p, scratchRule) {
		t.Errorf("worker prompt states the scratch rule before the worktree rule: %q", p)
	}
	if strings.Index(p, scratchRule) > strings.Index(p, "do x") {
		t.Errorf("worker prompt states the scratch rule after the request: %q", p)
	}
}

// Both reviewer prompts, the review and the verification, carry the scratch
// rule exactly once each.
func TestReviewerPromptsCarryTheScratchRuleOnce(t *testing.T) {
	a := promptAgent("/bin/anjir2", "T-7")
	for name, p := range map[string]string{
		"reviewer": reviewerPrompt("", reviewTextRule, "do x", a, "main", nil, "a | 1 +"),
		"verify":   verifyPrompt("", reviewTextRule, "do x", a, "main", nil, "a | 1 +", "found a bug"),
	} {
		if n := strings.Count(p, scratchRule); n != 1 {
			t.Errorf("%s prompt carries the scratch rule %d times, want 1", name, n)
		}
	}
}

// The spec and the plan prompts are fresh sessions too: each carries the scratch
// rule exactly once, as its own paragraph right after the worktree rule.
func TestSpecAndPlanPromptsCarryTheScratchRuleOnce(t *testing.T) {
	a := promptAgent("/bin/anjir2", "T-7")
	for name, p := range map[string]string{
		"spec": specPrompt("spec-writer", "", textRule, "do x", a, nil),
		"plan": planPrompt("plan-writer", "", textRule, "do x", a, nil),
	} {
		if n := strings.Count(p, scratchRule); n != 1 {
			t.Errorf("%s prompt carries the scratch rule %d times, want 1", name, n)
		}
		if !strings.Contains(p, wantWorktreeRule+"\n\n"+scratchRule+"\n\n") {
			t.Errorf("%s prompt lacks the scratch rule as its own paragraph after the worktree rule: %q", name, p)
		}
	}
}

// TestWorkerPromptWithRules: the worker prompt holds the user rules block.
func TestWorkerPromptWithRules(t *testing.T) {
	a := promptAgent("/bin/anjir2", "T-7")
	userRules := "U-1 test-rule\nwords: test words\n"
	p := workerPromptWithRules("", textRule, userRules, "do x", a, nil)
	if !strings.Contains(p, "User rules (the user's words; they win over this prompt where they apply):") {
		t.Errorf("worker prompt lacks user rules header: %q", p)
	}
	if !strings.Contains(p, userRules) {
		t.Errorf("worker prompt lacks user rules block: %q", p)
	}
	// Empty rules adds nothing
	p2 := workerPromptWithRules("", textRule, "", "do x", a, nil)
	if strings.Contains(p2, "User rules") {
		t.Errorf("worker prompt with empty rules carries user rules header: %q", p2)
	}
}

// TestReviewerPromptWithRules: the reviewer prompt holds the user rules block.
func TestReviewerPromptWithRules(t *testing.T) {
	a := promptAgent("/bin/anjir2", "T-7")
	userRules := "U-1 test-rule\nwords: test words\n"
	p := reviewerPromptWithRules("", reviewTextRule, userRules, "do x", a, "main", nil, "a | 1 +")
	if !strings.Contains(p, "User rules (the user's words; they win over this prompt where they apply):") {
		t.Errorf("reviewer prompt lacks user rules header: %q", p)
	}
	if !strings.Contains(p, userRules) {
		t.Errorf("reviewer prompt lacks user rules block: %q", p)
	}
	// Empty rules adds nothing
	p2 := reviewerPromptWithRules("", reviewTextRule, "", "do x", a, "main", nil, "a | 1 +")
	if strings.Contains(p2, "User rules") {
		t.Errorf("reviewer prompt with empty rules carries user rules header: %q", p2)
	}
}

// TestSpecPromptWithRules: the spec prompt holds the user rules block.
func TestSpecPromptWithRules(t *testing.T) {
	a := promptAgent("/bin/anjir2", "T-7")
	userRules := "U-1 test-rule\nwords: test words\n"
	p := specPromptWithRules("spec-writer", "", textRule, userRules, "do x", a, nil)
	if !strings.Contains(p, "User rules (the user's words; they win over this prompt where they apply):") {
		t.Errorf("spec prompt lacks user rules header: %q", p)
	}
	if !strings.Contains(p, userRules) {
		t.Errorf("spec prompt lacks user rules block: %q", p)
	}
	// Empty rules adds nothing
	p2 := specPromptWithRules("spec-writer", "", textRule, "", "do x", a, nil)
	if strings.Contains(p2, "User rules") {
		t.Errorf("spec prompt with empty rules carries user rules header: %q", p2)
	}
}

// TestPlanPromptWithRules: the plan prompt holds the user rules block.
func TestPlanPromptWithRules(t *testing.T) {
	a := promptAgent("/bin/anjir2", "T-7")
	userRules := "U-1 test-rule\nwords: test words\n"
	p := planPromptWithRules("plan-writer", "", textRule, userRules, "do x", a, nil)
	if !strings.Contains(p, "User rules (the user's words; they win over this prompt where they apply):") {
		t.Errorf("plan prompt lacks user rules header: %q", p)
	}
	if !strings.Contains(p, userRules) {
		t.Errorf("plan prompt lacks user rules block: %q", p)
	}
	// Empty rules adds nothing
	p2 := planPromptWithRules("plan-writer", "", textRule, "", "do x", a, nil)
	if strings.Contains(p2, "User rules") {
		t.Errorf("plan prompt with empty rules carries user rules header: %q", p2)
	}
}
