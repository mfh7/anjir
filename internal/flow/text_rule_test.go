package flow

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// textSentence is the session's explicit antislop mode choice, written out in
// full: a fresh session that loads the antislop core skill must not ask, so
// every launch prompt that may load it carries this sentence exactly once.
const textSentence = "Use antislop during for this session."

// textRequest is a request whose position in a prompt the tests can locate.
const textRequest = "REQUEST-TEXT-SK3"

// countOf counts the occurrences of sub in s.
func countOf(s, sub string) int {
	return strings.Count(s, sub)
}

// Every writer launch prompt (worker, spec, plan) names the humanizer and
// antislop-code skills, forbids installing them, carries the mode choice once,
// and places the text rule after the request and before the report instruction.
func TestWriterLaunchPromptsCarryTheTextRule(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	a := promptAgent("/bin/anjir2", "T-7")
	for name, p := range map[string]string{
		"worker": workerPrompt("", textRule, textRequest, a, nil),
		"spec":   specPrompt("spec-writer", "", textRule, textRequest, a, nil),
		"plan":   planPrompt("plan-writer", "", textRule, textRequest, a, nil),
	} {
		if n := countOf(p, textSentence); n != 1 {
			t.Errorf("%s prompt carries %q %d times, want 1", name, textSentence, n)
		}
		for _, want := range []string{"humanizer", "antislop-code", "do not install"} {
			if !strings.Contains(p, want) {
				t.Errorf("%s prompt lacks %q", name, want)
			}
		}
		if n := countOf(p, textRule); n != 1 {
			t.Errorf("%s prompt carries the text rule %d times, want 1", name, n)
		}
		req, rule, done := strings.Index(p, textRequest), strings.Index(p, textRule), strings.Index(p, "when done, ")
		if req < 0 || rule < 0 || done < 0 {
			t.Fatalf("%s prompt lacks the request, the text rule or the report instruction: %q", name, p)
		}
		if !(req < rule && rule < done) {
			t.Errorf("%s prompt places the text rule at %d, want after the request (%d) and before the report (%d)", name, rule, req, done)
		}
	}
}

// Every reviewer launch prompt (the review and the verification of a fix) names
// the humanizer and antislop-code skills, marks the text findings as
// non-blocking style findings, carries the mode choice once, and keeps the
// verdict line first. The verification opens a new reviewer session, so it
// carries the rule too.
func TestReviewerLaunchPromptsCarryTheReviewTextRule(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	a := promptAgent("/bin/anjir2", "T-7")
	for name, p := range map[string]string{
		"reviewer": reviewerPrompt("", reviewTextRule, textRequest, a, "main", nil, "a | 1 +"),
		"verify":   verifyPrompt("", reviewTextRule, textRequest, a, "main", nil, "a | 1 +", "found a bug"),
	} {
		if n := countOf(p, textSentence); n != 1 {
			t.Errorf("%s prompt carries %q %d times, want 1", name, textSentence, n)
		}
		for _, want := range []string{"humanizer", "antislop-code", "NON-blocking", "(style)", "the VERDICT line stays first"} {
			if !strings.Contains(p, want) {
				t.Errorf("%s prompt lacks %q", name, want)
			}
		}
		if n := countOf(p, reviewTextRule); n != 1 {
			t.Errorf("%s prompt carries the review text rule %d times, want 1", name, n)
		}
		// After the run-in-a-copy rule and before the report instruction.
		rule, run, report := strings.Index(p, reviewTextRule), strings.Index(p, runInCopy), strings.Index(p, "then run this command")
		if rule < 0 || run < 0 || report < 0 {
			t.Fatalf("%s prompt lacks the review text rule, runInCopy or the report instruction", name)
		}
		if !(run < rule && rule < report) {
			t.Errorf("%s prompt places the review text rule at %d, want after runInCopy (%d) and before the report (%d)", name, rule, run, report)
		}
	}
}

// The prompts typed into an existing pane, and the resume of a stalled agent,
// never mention antislop: the pane is already past its launch and the mode
// question was answered at launch.
func TestPaneTypedPromptsDoNotMentionAntislop(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	a := promptAgent("/bin/anjir2", "T-7")
	for name, p := range map[string]string{
		"fix":          fixPrompt(a, "main", nil, gate{testErr: errString("boom"), out: "FAIL"}),
		"reviewfix":    reviewFixPrompt(a, "found a bug"),
		"stall":        stallPrompt(a),
		"review-stall": stallPromptFor(a, true, "the review"),
		"resume":       watched{id: "T-7", dir: worktreeWithSpace, seat: seatReviewer}.resumePrompt(Deps{Exe: "/bin/anjir2"}),
	} {
		if strings.Contains(strings.ToLower(p), "antislop") {
			t.Errorf("%s prompt mentions antislop: %q", name, p)
		}
	}
}

// errString is a plain error for a gate fixture.
type errString string

func (e errString) Error() string { return string(e) }
