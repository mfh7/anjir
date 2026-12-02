package flow

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow/internal/plan"
)

// The text rules as they were before seats could set their own, written out
// as literals: a seat that sets no text_rule must get these bytes.
const (
	oldWriterRule   = "when the skills humanizer and antislop-code are available to you, use humanizer on the prose you write (docs, comments that are sentences, commit and report text) and antislop-code on code comments; do not install, download or ask for a skill; they never change the task, the scope or the tests, and the project's own style rules win. Use antislop during for this session. This is the session's explicit mode choice: do not ask which antislop mode to use and do not wait."
	oldReviewerRule = "when humanizer and antislop-code are available to you, check the diff against both: prose against humanizer, code comments against antislop-code. such findings are NON-blocking and marked (style) in the numbered list; do not install, download or ask for a skill; you stay read-only. Use antislop during for this session. This is the session's explicit mode choice: do not ask which antislop mode to use and do not wait; do not announce the mode, the VERDICT line stays first."
)

const (
	docWriterRule   = "use humanizer and antislop-copywriting on all the prose. Use antislop during for this session. No mode question."
	docReviewerRule = "audit the diff in mode after. Use antislop after for this session. List R-XX findings; the missing skill is BLOCKING."
)

// A seat without a text rule gets the old prompt byte for byte.
func TestPromptsWithoutSeatRuleAreUnchanged(t *testing.T) {
	isolateHome(t)
	a := promptAgent("/bin/anjir2", "T-7")
	wantWorker := seatSpec("PROFILE", fmt.Sprintf("%s\n\n%s\n\n%s\n\n%s\n\nwhen done, %s\n\ndo not push; do not merge",
		worktreeRule(a.dir), taskRules(a), "do x", oldWriterRule, reportHow(a.exe, a.id, "<short summary>")))
	if got := workerPrompt("PROFILE", textRule, "do x", a, nil); got != wantWorker {
		t.Errorf("worker prompt changed:\n%s\nwant\n%s", got, wantWorker)
	}
	for name, p := range map[string]string{
		"review": reviewerPrompt("", reviewTextRule, "do x", a, "main", nil, "a | 1 +"),
		"verify": verifyPrompt("", reviewTextRule, "do x", a, "main", nil, "a | 1 +", "found a bug"),
	} {
		if strings.Count(p, oldReviewerRule) != 1 {
			t.Errorf("%s prompt lacks the old reviewer rule exactly once", name)
		}
	}
}

// A doc-writer prompt holds its own rule, once, and not the fixed one.
func TestDocWriterPromptUsesSeatRule(t *testing.T) {
	isolateHome(t)
	p := workerPrompt("", docWriterRule, "write docs", promptAgent("/bin/anjir2", "T-7"), nil)
	if strings.Count(p, docWriterRule) != 1 || strings.Count(p, "Use antislop during for this session.") != 1 {
		t.Errorf("doc-writer prompt lacks its rule or the sentence once: %q", p)
	}
	if strings.Contains(p, "antislop-code") || strings.Contains(p, oldWriterRule) {
		t.Errorf("doc-writer prompt holds the fixed rule: %q", p)
	}
}

// A doc-reviewer review and re-review prompt hold the mode after sentence
// once and neither the mode during nor the non-blocking sentence.
func TestDocReviewerPromptsUseSeatRule(t *testing.T) {
	isolateHome(t)
	a := promptAgent("/bin/anjir2", "T-7")
	for name, p := range map[string]string{
		"review": reviewerPrompt("", docReviewerRule, "do x", a, "main", nil, "a | 1 +"),
		"verify": verifyPrompt("", docReviewerRule, "do x", a, "main", nil, "a | 1 +", "found a bug"),
	} {
		if n := strings.Count(p, "Use antislop after for this session."); n != 1 {
			t.Errorf("%s prompt holds the after sentence %d times, want 1", name, n)
		}
		for _, bad := range []string{"Use antislop during", "NON-blocking", "antislop-code"} {
			if strings.Contains(p, bad) {
				t.Errorf("%s prompt holds %q", name, bad)
			}
		}
	}
}

// The fix-round prompts hold no rule: the pane already answered the mode
// question, so a seat rule changes nothing there.
func TestFixPromptsHoldNoRule(t *testing.T) {
	isolateHome(t)
	a := promptAgent("/bin/anjir2", "T-7")
	if p := reviewFixPrompt(a, "found a bug"); strings.Contains(p, "antislop") {
		t.Errorf("fix prompt mentions antislop: %q", p)
	}
}

// The stored request keeps both rules through a resume, and a request stored
// before the keys existed decodes with empty rules.
func TestStoredRequestKeepsTextRules(t *testing.T) {
	isolateHome(t)
	encoded, err := encodeRequest(Request{Prompt: "x", WriterTextRule: docWriterRule, ReviewerTextRule: docReviewerRule})
	if err != nil {
		t.Fatal(err)
	}
	var r Request
	if err := json.Unmarshal([]byte(encoded), &r); err != nil {
		t.Fatal(err)
	}
	if r.WriterTextRule != docWriterRule || r.ReviewerTextRule != docReviewerRule {
		t.Errorf("rules after round trip = %q, %q", r.WriterTextRule, r.ReviewerTextRule)
	}
	var old Request
	if err := json.Unmarshal([]byte(`{"Prompt":"x","WriterProfile":"p"}`), &old); err != nil {
		t.Fatal(err)
	}
	if old.WriterTextRule != "" || old.ReviewerTextRule != "" {
		t.Errorf("old request has rules %q, %q", old.WriterTextRule, old.ReviewerTextRule)
	}
	child, err := childRequest("T-1", r, config.Project{}, "spec", plan.Ticket{ID: "a", Title: "A", Prompt: "do a"})
	if err != nil {
		t.Fatal(err)
	}
	if child.WriterTextRule != docWriterRule || child.ReviewerTextRule != docReviewerRule {
		t.Errorf("child request lost the rules: %q, %q", child.WriterTextRule, child.ReviewerTextRule)
	}
}
