package watchdog

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/decide"
)

// permissionLine is the command line of the T-177 writer pane's tool
// permission prompt. It is longer than 120 runes.
const permissionLine = "Dangerous rm operation on possibly-empty variable path: $S/$m in `rm -rf $S/$m` (rewrite it as \"${S:?}\"/\"${m:?}\" or use a literal path)"

// permissionCountdownCapture is the T-177 capture: a permission prompt with the
// harness countdown on screen.
const permissionCountdownCapture = permissionLine + "\n" +
	"⚠ Claude Code will automatically block this request in 1:54, to avoid holding up an unattended session\n" +
	"\n" +
	"Do you want to proceed?\n" +
	"❯ 1. Yes\n" +
	"  2. No"

// permissionNoCountdownCapture is the same prompt without the countdown line.
const permissionNoCountdownCapture = permissionLine + "\n" +
	"\n" +
	"Do you want to proceed?\n" +
	"❯ 1. Yes\n" +
	"  2. No"

// permissionCountingDecider answers every question with Yes and counts its
// calls, so a test can prove the chain was never asked.
type permissionCountingDecider struct {
	calls int
}

func (d *permissionCountingDecider) Name() string { return "permission-counting" }

func (d *permissionCountingDecider) Decide(context.Context, decide.Question) (decide.Answer, bool, error) {
	d.calls++
	return decide.Answer{Choice: "Yes", Source: "fake"}, true, nil
}

func permissionRun(text string) Run {
	return Run{
		RunID: 1,
		Task:  "T-1",
		Pane:  "w8:p5",
		Role:  "code-writer", Writer: true,
		Status: "blocked",
		Dialog: &decide.Question{Kind: "permission", Text: text, Options: []string{"Yes", "No"}},
	}
}

// TestPermissionCountdownIsNoAction proves a permission prompt with the
// countdown on screen gets no action: the harness blocks it by itself, so the
// watchdog neither types nor escalates.
func TestPermissionCountdownIsNoAction(t *testing.T) {
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	run := permissionRun(permissionCountdownCapture)

	action := evaluateRun(run, now, 10*time.Minute, nil)
	if action.Kind != "none" {
		t.Fatalf("Kind = %q, want none", action.Kind)
	}
	if action.Reason != "permission prompt: the harness blocks it by itself" {
		t.Errorf("Reason = %q", action.Reason)
	}
	if got := Evaluate(Input{Now: now, Runs: []Run{run}}); len(got) != 0 {
		t.Errorf("Evaluate = %+v, want no action", got)
	}
}

// TestPermissionWithoutCountdownEscalatesWithCommand proves a permission prompt
// that waits for the user escalates once, never decides, and names the command
// line cut to 120 runes.
func TestPermissionWithoutCountdownEscalatesWithCommand(t *testing.T) {
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	run := permissionRun(permissionNoCountdownCapture)

	action := evaluateRun(run, now, 10*time.Minute, nil)
	if action.Kind != "escalate" {
		t.Fatalf("Kind = %q, want escalate", action.Kind)
	}
	if action.Question != nil {
		t.Errorf("Question = %+v, want none: the chain must not see it", action.Question)
	}
	const prefix = "permission prompt waits for the user: "
	if !strings.HasPrefix(action.Reason, prefix) {
		t.Fatalf("Reason = %q, want prefix %q", action.Reason, prefix)
	}
	cut := strings.TrimPrefix(action.Reason, prefix)
	if n := len([]rune(cut)); n != 120 {
		t.Errorf("command part = %d runes, want 120", n)
	}
	if !strings.HasPrefix(permissionLine, cut) {
		t.Errorf("command part = %q, want a prefix of the command line", cut)
	}
	if got := Evaluate(Input{Now: now, Runs: []Run{run}}); len(got) != 1 || got[0].Kind != "escalate" || got[0].RunID != 1 {
		t.Errorf("Evaluate = %+v, want one escalate of run 1", got)
	}
}

// TestPermissionReasonNamesTheCommand proves the reason names Question.Command
// when the screen reader filled it, cut to 600 runes and followed by the seat
// answer hint, and keeps today's 120-rune command line when it is empty.
func TestPermissionReasonNamesTheCommand(t *testing.T) {
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	const prefix = "permission prompt waits for the user: "
	const answerEnding = "; anjir2 seat answer T-1 --allow-once or --deny, outside the list ask the user"

	t.Run("command set", func(t *testing.T) {
		run := permissionRun(permissionNoCountdownCapture)
		run.Dialog.Command = "go test ./..."
		action := evaluateRun(run, now, 10*time.Minute, nil)
		if want := prefix + "go test ./..." + answerEnding; action.Kind != "escalate" || action.Reason != want {
			t.Errorf("action = %q / %q, want escalate / %q", action.Kind, action.Reason, want)
		}
	})

	t.Run("command not set", func(t *testing.T) {
		run := permissionRun(permissionNoCountdownCapture)
		action := evaluateRun(run, now, 10*time.Minute, nil)
		if !strings.HasPrefix(action.Reason, prefix) {
			t.Fatalf("Reason = %q, want prefix %q", action.Reason, prefix)
		}
		cut := strings.TrimPrefix(action.Reason, prefix)
		if n := len([]rune(cut)); n != 120 {
			t.Errorf("command part = %d runes, want 120", n)
		}
		if !strings.HasPrefix(permissionLine, cut) {
			t.Errorf("command part = %q, want a prefix of the command line", cut)
		}
		if strings.Contains(action.Reason, "seat answer") {
			t.Errorf("Reason = %q, want no seat answer hint when the command is not set", action.Reason)
		}
	})

	t.Run("longer than 600 runes", func(t *testing.T) {
		run := permissionRun(permissionNoCountdownCapture)
		run.Dialog.Command = strings.Repeat("x", 700)
		action := evaluateRun(run, now, 10*time.Minute, nil)
		want := prefix + strings.Repeat("x", 600) + answerEnding
		if action.Reason != want {
			t.Errorf("Reason = %d runes, want the first 600 x's and the hint", len([]rune(action.Reason)))
		}
	})
}

// TestPermissionShortCommandReason proves a short command line is named whole,
// and a backquoted line is preferred over the first line.
func TestPermissionShortCommandReason(t *testing.T) {
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	text := "Run the tests now?\nBash command `go test ./...`\n\nDo you want to proceed?\n1. Yes\n2. No"
	action := evaluateRun(permissionRun(text), now, 10*time.Minute, nil)
	const want = "permission prompt waits for the user: Bash command `go test ./...`"
	if action.Kind != "escalate" || action.Reason != want {
		t.Errorf("action = %q / %q, want escalate / %q", action.Kind, action.Reason, want)
	}
}

// TestPermissionNeverReachesChain proves a permission question is never
// decided: Resolve escalates without consulting the chain, even when a decider
// would answer Yes and the question is marked reversible (so a model decider
// would run). The control case shows the same reversible question of another
// kind does reach the decider, so the zero count is meaningful.
func TestPermissionNeverReachesChain(t *testing.T) {
	// These texts hold no forbidden word, so the chain would otherwise reach
	// the decider; the T-177 captures (with "rm") are covered below.
	texts := map[string]string{
		"with countdown":    "Build the package now\n⚠ Claude Code will automatically block this request in 1:54, to avoid holding up an unattended session\n\nDo you want to proceed?\n1. Yes\n2. No",
		"without countdown": "Build the package now\n\nDo you want to proceed?\n1. Yes\n2. No",
		"plain yes":         "Do you want to proceed?\n1. Yes\n2. No",
		"t-177 capture":     permissionCountdownCapture,
	}
	for name, text := range texts {
		t.Run(name, func(t *testing.T) {
			d := &permissionCountingDecider{}
			chain := decide.Chain{Deciders: []decide.Decider{d}}
			q := decide.Question{Kind: "permission", Text: text, Options: []string{"Yes", "No"}, Reversible: true}

			action, line := Resolve(context.Background(), chain, q)
			if d.calls != 0 {
				t.Errorf("decider calls = %d, want 0", d.calls)
			}
			if action.Kind != "escalate" {
				t.Errorf("Kind = %q, want escalate", action.Kind)
			}
			if !strings.HasPrefix(line, "permission: asked the user") {
				t.Errorf("event line = %q, want the user line", line)
			}
		})
	}

	t.Run("control: same question as an action reaches the decider", func(t *testing.T) {
		d := &permissionCountingDecider{}
		chain := decide.Chain{Deciders: []decide.Decider{d}}
		q := decide.Question{Kind: "action", Text: "Build the package now?", Options: []string{"Yes", "No"}, Reversible: true}
		action, _ := Resolve(context.Background(), chain, q)
		if d.calls != 1 || action.Kind != "answer" {
			t.Fatalf("control: calls = %d, Kind = %q; want 1 and answer", d.calls, action.Kind)
		}
	})
}
