package main

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// usageCommandWords returns the command word of each usage line that starts a
// command. Such a line is indented by exactly two spaces; a continuation line
// is indented further, so it is not counted.
func usageCommandWords(text string) map[string]bool {
	words := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "   ") {
			continue
		}
		if fields := strings.Fields(line); len(fields) > 0 {
			words[fields[0]] = true
		}
	}
	return words
}

// TestUsageListsRunScopeTestCmdAndClean: the usage text names the run flags
// --scope and --test-cmd, and it has a clean line.
func TestUsageListsRunScopeTestCmdAndClean(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for _, want := range []string{"--scope a/,b.md", "--test-cmd \"<cmd>\""} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q:\n%s", want, usage)
		}
	}
	if !usageCommandWords(usage)["clean"] {
		t.Errorf("usage lacks a clean line:\n%s", usage)
	}
	if !strings.Contains(usage, "  clean [T-n]") {
		t.Errorf("usage lacks the clean [T-n] line:\n%s", usage)
	}
}

// TestUsageNamesGc: the usage text has the gc command line and says what
// --closed removes and when it asks (GitHub #45 stage 2).
func TestUsageNamesGc(t *testing.T) {
	for _, want := range []string{
		"\n  gc [--project DIR] [--closed]",
		"--closed removes the worktrees and branches of the",
		"reaping their orphans by verified pids",
		"listed and never removed",
	} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q:\n%s", want, usage)
		}
	}
	if !usageCommandWords(usage)["gc"] {
		t.Errorf("usage lacks a gc line:\n%s", usage)
	}
}

// TestUsageNamesBriefCheck: the usage text has the brief check line, so the
// command added in init() is listed for a reader of help.
func TestUsageNamesBriefCheck(t *testing.T) {
	if want := "  brief check [--review] <file>"; !strings.Contains(usage, want) {
		t.Errorf("usage lacks %q:\n%s", want, usage)
	}
}

// TestUsageNamesBriefWrite: the usage text has the brief write line, its
// fix-mode continuation line and the --detach line, and the brief command's own
// usage names --detach on both brief write lines.
func TestUsageNamesBriefWrite(t *testing.T) {
	for _, want := range []string{
		"\n  brief write --from <file> --out <file> [--detach]   write a new brief on the brief-writer seat's lane",
		"\n                             --fix <D-n|file> --brief <file> --out <file> [--detach]: one fix round of a brief",
		"\n                             --detach: run the call in the background and return once its task is registered",
	} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q:\n%s", want, usage)
		}
	}
	for _, want := range []string{
		"\n       anjir2 brief write --from <file> --out <file> [--detach]\n",
		"\n       anjir2 brief write --fix <D-n|file> --brief <file> --out <file> [--detach]",
	} {
		if !strings.Contains(briefUsage, want) {
			t.Errorf("briefUsage lacks %q:\n%s", want, briefUsage)
		}
	}
}

// TestUsageListsEveryCommand: every key of the full command table, including
// the commands that other files register in init(), starts a usage line. A
// command added later without a usage line fails here.
func TestUsageListsEveryCommand(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	words := usageCommandWords(usage)
	if len(commands) == 0 {
		t.Fatal("the command table is empty")
	}
	for name := range commands {
		t.Run(name, func(t *testing.T) {
			if !words[name] {
				t.Errorf("usage has no line that starts with the command %q:\n%s", name, usage)
			}
		})
	}
}

// TestUsageNamesDetach: the run flags line names --detach before --no-board,
// and the line under it says what the flag does.
func TestUsageNamesDetach(t *testing.T) {
	for _, want := range []string{"--detach  --no-board", "--detach returns once the task is registered"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q:\n%s", want, usage)
		}
	}
}

// TestUsageNamesContinueDetach: the continue line names --detach after
// --dry-run, and its text says what the flag does.
func TestUsageNamesContinueDetach(t *testing.T) {
	for _, want := range []string{"continue T-n [--dry-run] [--detach]", "--detach returns once the task is claimed"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q:\n%s", want, usage)
		}
	}
}

// TestUsageNamesContinueToBranch: the continue line names --to-branch after
// --decision, and its text says the landing carries the task's own commits
// onto a new branch from the current base, leaving the base untouched. The
// continue command's own usage line carries the flag too.
func TestUsageNamesContinueToBranch(t *testing.T) {
	for _, want := range []string{
		"[--fix-ok D-n] [--findings <file>] [--to-branch <name>] [--onto-branch <name>]",
		"--to-branch <name> lands a ready task held with run --hold as its own",
		"commits on a new branch <name> from the current base, and leaves the base branch untouched",
	} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q:\n%s", want, usage)
		}
	}
	if !strings.Contains(usageContinue, "[--size-ok D-n] [--fix-ok D-n] [--findings <file>] [--to-branch <name>] [--onto-branch <name>]") {
		t.Errorf("usageContinue = %q, want the --onto-branch flag last", usageContinue)
	}
}

// TestUsageNamesContinueOntoBranch: the top-level usage text (what
// `anjir2 --help` prints) names --onto-branch after --to-branch in the
// continue line, and its block says the landing joins the task's own commits
// onto an EXISTING branch by a fast-forward or one merge commit, never
// rewriting it (GitHub #62). The continue command's own one-line usage carries
// the flag last; `anjir2 continue --help` prints that single line, not this
// block.
func TestUsageNamesContinueOntoBranch(t *testing.T) {
	for _, want := range []string{
		"[--to-branch <name>] [--onto-branch <name>]",
		"--onto-branch <name> lands a ready task held with run --hold as its own",
		"commits onto the existing branch <name>, by a fast-forward or one merge commit",
		"onto its tip; the branch's history is never rewritten and the base stays untouched",
	} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q:\n%s", want, usage)
		}
	}
	if !strings.HasSuffix(usageContinue, "[--to-branch <name>] [--onto-branch <name>]") {
		t.Errorf("usageContinue = %q, want the --onto-branch flag last", usageContinue)
	}
}

// TestUsageNamesStopGoneClient: the stop line's text says what anjir2 stop does
// when a nonempty process list does not list the client pid, the way
// stopGoneClient records it since T-1261 (GitHub #40, #41).
func TestUsageNamesStopGoneClient(t *testing.T) {
	for _, want := range []string{
		`  stop T-n [--outside] "<reason>"`,
		"which records it stopped; when a nonempty",
		"process list does not list the client pid, anjir2 stop records the stop without a signal",
	} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q:\n%s", want, usage)
		}
	}
}

// TestUsageNamesQuotaYesAllGates: the decision answer help line and the
// --quota-yes flag description name every gate the mark applies to.
func TestUsageNamesQuotaYesAllGates(t *testing.T) {
	const line = `  decision answer D-n "<answer>" --by user|architect|delegate [--quota-yes] [--option x | --no-option]   answer an open decision; --option records the letter of a lettered question's option chosen; --no-option keeps an answer that chooses none of them, never as a yes; --quota-yes marks the user's answer as a yes for --quota-ok, --fix-ok and --size-ok`
	if !strings.Contains(usage, line) {
		t.Errorf("usage lacks the decision answer help line %q:\n%s", line, usage)
	}
	const flag = "mark the user's answer as a yes for --quota-ok, --fix-ok and --size-ok (an old decision that stores no option)"
	if quotaYesFlagUsage != flag {
		t.Errorf("quotaYesFlagUsage = %q, want %q", quotaYesFlagUsage, flag)
	}
	if strings.Contains(usage, "a yes for --quota-ok\n") {
		t.Errorf("usage still says the mark is only for --quota-ok:\n%s", usage)
	}
}

// TestUsageListsQuotaOK: the help text names the run flag that runs a lane
// under its quota ask line after the user answered.
func TestUsageListsQuotaOK(t *testing.T) {
	for _, want := range []string{"--quota-ok D-n", "under its quota ask line"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q:\n%s", want, usage)
		}
	}
}

// TestUsageListsSizeOK: the help text names the run flag that lets a ticket go
// over the [size] ticket cap after the user or a delegate answered, and its
// line follows the --quota-ok line.
func TestUsageListsSizeOK(t *testing.T) {
	for _, want := range []string{"--size-ok D-n", "over the [size] ticket cap"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q:\n%s", want, usage)
		}
	}
	quota := strings.Index(usage, "--quota-ok D-n")
	size := strings.Index(usage, "--size-ok D-n")
	if quota < 0 || size < 0 {
		t.Fatalf("usage: --quota-ok at %d, --size-ok at %d; want both", quota, size)
	}
	if size < quota {
		t.Errorf("usage names --size-ok at %d before --quota-ok at %d", size, quota)
	}
}

// TestUsageListsRoundsOK: the help text names the run flag that grants one
// more brief round, shows the brief question, and its line follows --size-ok.
func TestUsageListsRoundsOK(t *testing.T) {
	for _, want := range []string{"--rounds-ok D-n", `brief: run "<task title>": start another brief round? (a) yes, (b) no`} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q:\n%s", want, usage)
		}
	}
	if !strings.Contains(runUsageLine, "[--size-ok D-n] [--rounds-ok D-n]") {
		t.Errorf("runUsageLine lacks [--size-ok D-n] [--rounds-ok D-n]:\n%s", runUsageLine)
	}
}

// TestUsageNamesMerge: the help flag list names --merge, and the run usage
// line carries [--merge <rev>] once, after [--brief-only].
func TestUsageNamesMerge(t *testing.T) {
	const help = "                             --merge <rev>  merge that commit"
	if n := strings.Count(usage, help); n != 1 {
		t.Errorf("usage has %d of %q, want 1", n, help)
	}
	if n := strings.Count(runUsageLine, "[--merge <rev>]"); n != 1 {
		t.Errorf("run usage line has %d of [--merge <rev>], want 1: %s", n, runUsageLine)
	}
	brief := strings.Index(runUsageLine, "[--brief-only]")
	merge := strings.Index(runUsageLine, "[--merge <rev>]")
	if brief < 0 || merge < 0 || merge < brief {
		t.Errorf("run usage line = %q, want [--merge <rev>] after [--brief-only]", runUsageLine)
	}
}

// TestUsageListsContinueQuotaOK: the continue line names --quota-ok after
// --decision, so the continue's own answer is listed.
func TestUsageListsContinueQuotaOK(t *testing.T) {
	if want := "[--reviewer-effort E] [--decision D-n] [--quota-ok D-n]"; !strings.Contains(usage, want) {
		t.Errorf("usage lacks %q:\n%s", want, usage)
	}
}

// TestUsageListsContinueSizeOK: the continue line names --size-ok after
// --quota-ok, and its text says what the flag continues.
func TestUsageListsContinueSizeOK(t *testing.T) {
	for _, want := range []string{"[--quota-ok D-n] [--size-ok D-n]", "continues a task stopped by its size"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q:\n%s", want, usage)
		}
	}
}

// TestUsageNamesHold: the run usage line carries [--hold] once, between
// [--brief-only] and [--merge <rev>], and the help names the flag and what
// continue does with it.
func TestUsageNamesHold(t *testing.T) {
	if n := strings.Count(runUsageLine, "[--hold]"); n != 1 {
		t.Errorf("run usage line has %d of [--hold], want 1: %s", n, runUsageLine)
	}
	brief, hold, merge := strings.Index(runUsageLine, "[--brief-only]"), strings.Index(runUsageLine, "[--hold]"), strings.Index(runUsageLine, "[--merge <rev>]")
	if brief < 0 || hold < 0 || merge < 0 || hold < brief || merge < hold {
		t.Errorf("run usage line = %q, want [--hold] between [--brief-only] and [--merge <rev>]", runUsageLine)
	}
	if !strings.Contains(usage, "--hold  in squash mode") || !strings.Contains(usage, "anjir2 continue lands it as a squash commit") {
		t.Errorf("usage lacks the --hold help")
	}
}

// TestUsageNamesNoBriefRound: the run usage line carries [--no-brief-round]
// once, between [--brief-only] and [--hold], and the help names the flag and
// its 10-line limit.
func TestUsageNamesNoBriefRound(t *testing.T) {
	if n := strings.Count(runUsageLine, "[--no-brief-round]"); n != 1 {
		t.Errorf("run usage line has %d of [--no-brief-round], want 1: %s", n, runUsageLine)
	}
	brief, noBrief, hold := strings.Index(runUsageLine, "[--brief-only]"), strings.Index(runUsageLine, "[--no-brief-round]"), strings.Index(runUsageLine, "[--hold]")
	if brief < 0 || noBrief < 0 || hold < 0 || noBrief < brief || hold < noBrief {
		t.Errorf("run usage line = %q, want [--no-brief-round] between [--brief-only] and [--hold]", runUsageLine)
	}
	for _, want := range []string{
		"--no-brief-round  skip the check of the task text when the change is at most",
		"10 lines in one file on the one-shot tier; a bigger change stops the task",
	} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q:\n%s", want, usage)
		}
	}
}

// TestUsageListsQueueRetire: the help text names the queue retire line.
func TestUsageListsQueueRetire(t *testing.T) {
	want := "queue retire --ids A-B --reason TEXT --decision D-n [--dry-run]"
	if !strings.Contains(usage, want) {
		t.Errorf("usage lacks %q:\n%s", want, usage)
	}
}
