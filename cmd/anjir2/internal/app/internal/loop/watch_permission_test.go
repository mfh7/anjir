package loop_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/decide"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// permissionCommand is the command line of the T-177 writer pane's tool
// permission prompt. It holds the forbidden word "rm".
const permissionCommand = "Dangerous rm operation on possibly-empty variable path: $S/$m in `rm -rf $S/$m` (rewrite it as \"${S:?}\"/\"${m:?}\" or use a literal path)"

// permissionCountdownTail is the T-177 capture: the permission prompt with the
// harness countdown on screen.
const permissionCountdownTail = permissionCommand + "\n" +
	"⚠ Claude Code will automatically block this request in 1:54, to avoid holding up an unattended session\n" +
	"\n" +
	"Do you want to proceed?\n" +
	"❯ 1. Yes\n" +
	"  2. No\n"

// permissionNoCountdownTail is the same prompt without the countdown line.
const permissionNoCountdownTail = permissionCommand + "\n" +
	"\n" +
	"Do you want to proceed?\n" +
	"❯ 1. Yes\n" +
	"  2. No\n"

// permissionOptionsTail is a prompt whose option lines parse as numbered
// options, so an answering chain would have a key to send.
const permissionOptionsTail = permissionCommand + "\n" +
	"\n" +
	"Do you want to proceed?\n" +
	"1. Yes\n" +
	"2. No\n"

// permissionSimpleScreen is the prompt block of the recorded simple screen,
// from the solid line to the footer.
const permissionSimpleScreen = `───────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
 Bash command
 Run all Go tests in the project

╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 go test ./...
╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌

 Do you want to proceed?
 ❯ 1. Yes
   2. Yes, and don’t ask again for: go test *
   3. Yes, and switch to auto mode · auto mode handles these prompts for you
   4. No

 tab to amend · ctrl+x r to report unwanted prompt · esc to cancel
`

// permissionAnsweringDecider answers every question with Yes and counts its
// calls: a permission prompt must never reach it.
type permissionAnsweringDecider struct {
	calls int
}

func (d *permissionAnsweringDecider) Name() string { return "permission-answering" }

func (d *permissionAnsweringDecider) Decide(context.Context, decide.Question) (decide.Answer, bool, error) {
	d.calls++
	return decide.Answer{Choice: "Yes", Source: "fake"}, true, nil
}

// permissionKeys records the keys sent to panes.
type permissionKeys struct {
	sent int
}

func (k *permissionKeys) SendKeys(context.Context, string, ...string) error {
	k.sent++
	return nil
}

// permissionNotify records the lines sent to the manager pane.
type permissionNotify struct {
	lines []string
}

func (n *permissionNotify) Notify(_ context.Context, _, text string) error {
	n.lines = append(n.lines, text)
	return nil
}

// TestPermissionPromptNeverAnswered drives a permission prompt through the real
// observer, Evaluate and the executor for two ticks, with an answering decider
// configured. The watchdog never types a key and never asks the chain. With the
// countdown on screen it does nothing; without it it escalates once.
func TestPermissionPromptNeverAnswered(t *testing.T) {
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name          string
		tail          string
		wantEscalates int
	}{
		{"countdown", permissionCountdownTail, 0},
		{"no countdown", permissionNoCountdownTail, 1},
		{"numbered options", permissionOptionsTail, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer l.Close()

			keys := &permissionKeys{}
			notify := &permissionNotify{}
			decider := &permissionAnsweringDecider{}
			exec := &loop.Executor{
				Sender:   keys,
				Notify:   notify,
				Recorder: l,
				Chain:    decide.Chain{Deciders: []decide.Decider{decider}},
				Manager:  "manager-pane",
			}

			f := newObserverFixture(t, now)
			f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now, Worktree: "/w/T-1"}}
			f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "blocked"}
			f.panes.tails["p1"] = tt.tail
			for tick := 0; tick < 2; tick++ {
				actions := watchdog.Evaluate(f.tick(t).Input)
				if err := exec.Apply(context.Background(), actions); err != nil {
					t.Fatalf("tick %d Apply: %v", tick, err)
				}
			}

			if keys.sent != 0 {
				t.Errorf("keys sent = %d, want none", keys.sent)
			}
			if decider.calls != 0 {
				t.Errorf("decider calls = %d, want 0", decider.calls)
			}
			events, err := l.Events("T-1")
			if err != nil {
				t.Fatalf("Events: %v", err)
			}
			escalates := 0
			for _, e := range events {
				if e.Kind == "escalate" {
					escalates++
				}
			}
			if escalates != tt.wantEscalates {
				t.Errorf("escalate rows = %d, want %d (the second tick must not repeat it)", escalates, tt.wantEscalates)
			}
			if len(notify.lines) != tt.wantEscalates {
				t.Errorf("notifies = %d, want %d", len(notify.lines), tt.wantEscalates)
			}
			if tt.wantEscalates == 1 && !strings.Contains(notify.lines[0], "permission prompt waits for the user: Dangerous rm operation") {
				t.Errorf("notify = %q, want the permission reason with the command", notify.lines[0])
			}
		})
	}
}

// TestPermissionNoticeOnce drives the recorded simple screen through the
// observer, Evaluate and the executor for three ticks, with the cursor moved
// to option 2 on the third. The manager gets one notice naming the command,
// and no key is sent.
func TestPermissionNoticeOnce(t *testing.T) {
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()

	keys := &permissionKeys{}
	notify := &permissionNotify{}
	decider := &permissionAnsweringDecider{}
	exec := &loop.Executor{
		Sender:   keys,
		Notify:   notify,
		Recorder: l,
		Chain:    decide.Chain{Deciders: []decide.Decider{decider}},
		Manager:  "manager-pane",
	}

	f := newObserverFixture(t, now)
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now, Worktree: "/w/T-1"}}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "blocked"}
	f.panes.tails["p1"] = permissionSimpleScreen
	moved := strings.Replace(permissionSimpleScreen, " ❯ 1. Yes", "   1. Yes", 1)
	moved = strings.Replace(moved, "   2. Yes, and don’t ask again for: go test *", " ❯ 2. Yes, and don’t ask again for: go test *", 1)
	if !strings.Contains(moved, " ❯ 2. Yes") {
		t.Fatal("cursor move edit did not apply")
	}
	for tick := 0; tick < 3; tick++ {
		if tick == 2 {
			f.panes.tails["p1"] = moved
		}
		actions := watchdog.Evaluate(f.tick(t).Input)
		if err := exec.Apply(context.Background(), actions); err != nil {
			t.Fatalf("tick %d Apply: %v", tick, err)
		}
	}

	if keys.sent != 0 {
		t.Errorf("keys sent = %d, want none", keys.sent)
	}
	if decider.calls != 0 {
		t.Errorf("decider calls = %d, want 0", decider.calls)
	}
	events, err := l.Events("T-1")
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	escalates := 0
	for _, e := range events {
		if e.Kind == "escalate" {
			escalates++
		}
	}
	if escalates != 1 {
		t.Errorf("escalate rows = %d, want 1", escalates)
	}
	if len(notify.lines) != 1 {
		t.Fatalf("notifies = %d, want 1", len(notify.lines))
	}
	if !strings.Contains(notify.lines[0], "permission prompt waits for the user: go test ./...") {
		t.Errorf("notify = %q, want the permission reason naming go test ./...", notify.lines[0])
	}
}
