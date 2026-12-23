package app_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/report"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// fixStopQuestion is the question a blocking verification of T-1 leaves.
const fixStopQuestion = "fix: continue T-1: one more fix round?"

// addVerifyStop makes the reviewed task's newest stop a blocking
// verification: "reviewed" and "fixed" checkpoints at the worktree HEAD, the
// verification's report as the flow consumed it, its verdict, an unset cause
// and its escalate line.
func addVerifyStop(t *testing.T, repo, id string) {
	t.Helper()
	l := openLedger(t, repo)
	_, worktree, ok, err := l.TaskRequest(id)
	if err != nil || !ok {
		t.Fatalf("TaskRequest: %v, ok %v", err, ok)
	}
	sha := git(t, worktree, "rev-parse", "HEAD")
	for _, cp := range []string{`"reviewed","sha":%q,"harness":"pi","model":"old-rev"}`, `"fixed","sha":%q,"harness":"pi","model":"test/model"}`} {
		if err := l.AddEvent(id, "checkpoint", fmt.Sprintf(`{"stage":`+cp, sha)); err != nil {
			t.Fatalf("AddEvent checkpoint: %v", err)
		}
	}
	inbox := filepath.Join(repo, ".anjir2", "inbox")
	if err := report.Write(inbox, id, "reviewer", "the fix misses the empty input\nVERDICT: blocking: empty input still drops a byte"); err != nil {
		t.Fatalf("write the verification report: %v", err)
	}
	if _, err := report.Wait(context.Background(), inbox, id, "reviewer", 0); err != nil {
		t.Fatalf("consume the verification report: %v", err)
	}
	if err := l.AddEvent(id, "verdict", "verify: VERDICT: blocking: empty input still drops a byte"); err != nil {
		t.Fatal(err)
	}
	addStopLine(t, l, id, "verification: VERDICT: blocking: empty input still drops a byte; worktree kept at "+worktree)
}

// spent is the refusal of T-1 once its fix round ran.
const spent = `continue refused: the last stop was a blocking verification; its one fix round after a blocking verification is spent, so it goes to the user: close it with anjir2 close T-1 "<reason>", or relaunch it with anjir2 run --supersedes T-1`

// addSpentStop is addVerifyStop, then the round's dispatch and its second
// blocking verification.
func addSpentStop(t *testing.T, repo, id string) {
	t.Helper()
	addVerifyStop(t, repo, id)
	l := openLedger(t, repo)
	if err := l.AddEvent(id, "dispatch", "continue: at review fix after a blocking verification by D-1 (1 of 3)"); err != nil {
		t.Fatal(err)
	}
	addStopLine(t, l, id, "verification: VERDICT: blocking: still drops a byte")
}

// TestContinueFixOK: a continue of a task stopped by a blocking verification
// takes its fix round only with the user's or a delegate's yes to its own
// question; every other answer is refused with the reason, a plain continue
// names the --fix-ok step, and the answer on a size stop is refused. Once the
// round is spent, every continue gets the spent refusal before its answer is
// read, and no plan is printed.
func TestContinueFixOK(t *testing.T) {
	cases := []struct {
		name, fixOK, question, answer, by, want, plan string
		stop                                          func(t *testing.T, repo, id string)
		live                                          bool
	}{
		{name: "no answer", want: "continue refused: the last stop was a blocking verification; continue it once with anjir2 continue T-1 --fix-ok D-n, the user's or a delegate's yes to the question fix: continue T-1:"},
		{name: "not a decision id", fixOK: "seven", want: `continue: --fix-ok "seven" is not a decision id (use D-n)`},
		{name: "no such decision", fixOK: "D-9", want: "continue: --fix-ok D-9 does not exist"},
		{name: "an open question", fixOK: "D-1", question: fixStopQuestion, by: "open", want: "continue: --fix-ok D-1 is not answered yet"},
		{name: "the architect's answer", fixOK: "D-1", question: fixStopQuestion, answer: "yes", by: "architect", want: "continue: --fix-ok D-1 was answered by architect; a fix round after a blocking verification needs the user's or a delegate's answer"},
		{name: "another question", fixOK: "D-1", question: "size: continue T-1: keep it whole?", answer: "yes", by: "user", want: "continue: --fix-ok D-1 is not the question fix: continue T-1:"},
		{name: "not a yes", fixOK: "D-1", question: fixStopQuestion, answer: "no", by: "user", want: `continue: --fix-ok D-1 is not a yes: "no"; a fix round after a blocking verification needs a yes; if the user's words are a yes, mark them with anjir2 decision answer D-1 --by user --quota-yes`},
		{name: "the user's yes", fixOK: "D-1", question: fixStopQuestion, answer: "ya", by: "user", plan: "continue T-1: review fix after a blocking verification (1 of 3)"},
		{name: "a delegate's yes", fixOK: "D-1", question: fixStopQuestion, answer: "yes", by: "delegate", plan: "continue T-1: review fix after a blocking verification (1 of 3)"},
		{name: "a size stop", fixOK: "D-1", question: fixStopQuestion, answer: "yes", by: "user", stop: addSizeStop, want: "continue refused: --fix-ok continues only a stop by a blocking verification"},
		{name: "a bare number", fixOK: "1", question: fixStopQuestion, answer: "yes", by: "user", plan: "continue T-1: review fix after a blocking verification (1 of 3)"},
		{name: "a spent round", stop: addSpentStop, want: spent},
		{name: "a spent round and a yes", fixOK: "D-1", question: fixStopQuestion, answer: "yes", by: "user", stop: addSpentStop, want: spent},
		{name: "a spent round and no decision id", fixOK: "seven", stop: addSpentStop, want: spent},
		{name: "a ready task and a yes", fixOK: "D-1", question: fixStopQuestion, answer: "yes", by: "user", stop: readyAfter(addVerifyStop), live: true, want: readyRefusal},
		{name: "a ready task with a spent round", fixOK: "D-1", question: fixStopQuestion, answer: "yes", by: "user", stop: readyAfter(addSpentStop), live: true, want: readyRefusal},
		{name: "a held ready task without findings", fixOK: "D-1", question: fixStopQuestion, answer: "yes", by: "user", stop: heldReadyAfter(addVerifyStop), live: true, want: readyRefusal + heldReadyFixSuffix},
		{name: "a spent round after a refused resume", fixOK: "seven", stop: func(t *testing.T, repo, id string) {
			addSpentStop(t, repo, id)
			if err := openLedger(t, repo).AddEvent(id, "escalate", "resume refused: the running writer is the fix round after a blocking verification"); err != nil {
				t.Fatal(err)
			}
		}, want: spent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testenv.TempDir(t)
			repo, id := quotaSeed(t, flow.TierReviewed)
			stop := tc.stop
			if stop == nil {
				stop = addVerifyStop
			}
			stop(t, repo, id)
			a, _ := fixContinueOn(t, repo, tc.fixOK)
			if tc.by == "open" {
				if _, err := openLedger(t, repo).AddOpenDecision(tc.question, ""); err != nil {
					t.Fatal(err)
				}
			} else if tc.question != "" {
				if _, err := a.AddDecision(repo, tc.question, tc.answer, tc.by, ""); err != nil {
					t.Fatalf("AddDecision: %v", err)
				}
			}
			before := taskState(t, repo, id)
			var out bytes.Buffer
			err := a.Continue(context.Background(), repo, id, !tc.live, flow.Lane{}, &out)
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) || out.Len() != 0 {
					t.Fatalf("Continue error = %v, printed %q; want %q and no plan", err, out.String(), tc.want)
				}
				if after := taskState(t, repo, id); after != before {
					t.Fatalf("task after the refusal = %q, want %q unchanged", after, before)
				}
				return
			}
			if err != nil {
				t.Fatalf("Continue: %v", err)
			}
			if got := strings.TrimSpace(out.String()); got != tc.plan {
				t.Fatalf("printed %q, want %q", got, tc.plan)
			}
		})
	}
}

// readyRefusal is the refusal of a fix answer on a ready task.
const readyRefusal = "continue refused: --fix-ok continues only a stop by a blocking verification; the last stop of this task was not one"

// readyAfter is the stop, then the task set ready, as an apply-mode task waits.
func readyAfter(stop func(t *testing.T, repo, id string)) func(t *testing.T, repo, id string) {
	return func(t *testing.T, repo, id string) {
		t.Helper()
		stop(t, repo, id)
		if err := openLedger(t, repo).SetStatus(id, "ready"); err != nil {
			t.Fatal(err)
		}
	}
}

// taskState is the task's status and its number of events.
func taskState(t *testing.T, repo, id string) string {
	t.Helper()
	l := openLedger(t, repo)
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s, %d events", task.Status, len(events))
}

// TestContinueFixOKRound: a live continue with the user's yes runs the round
// through the app: it records the round's dispatch with the answer, starts the
// fix writer and the verification, and on a second blocking verification it
// stops the task and prints no line.
func TestContinueFixOKRound(t *testing.T) {
	testenv.TempDir(t)
	repo, id := quotaSeed(t, flow.TierReviewed)
	addVerifyStop(t, repo, id)
	a, f := fixContinueOn(t, repo, "D-1")
	if _, err := a.AddDecision(repo, fixStopQuestion, "yes", "user", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	verifications := 0
	f.onRun = func(cwd, cmd string) {
		ref := reportRef.FindStringSubmatch(cmd)[1]
		if !strings.Contains(cmd, "read-only reviewer") {
			if err := os.WriteFile(filepath.Join(cwd, "fix.txt"), []byte("the fix\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			git(t, cwd, "add", "fix.txt")
			git(t, cwd, "commit", "-m", "writer: the fix")
			if err := a.Report(repo, ref, "done: fixed the empty input\nverify: project test"); err != nil {
				t.Fatalf("writer report: %v", err)
			}
			return
		}
		verifications++
		if err := a.ReportWithRole(repo, ref, "reviewer", "still wrong\nVERDICT: blocking: still drops a byte"); err != nil {
			t.Fatalf("verification report: %v", err)
		}
	}
	var out bytes.Buffer
	if err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &out); err == nil || out.Len() != 0 {
		t.Fatalf("Continue = %v, printed %q; want the second block's stop and no line", err, out.String())
	}
	l := openLedger(t, repo)
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	dispatched := false
	for _, e := range events {
		dispatched = dispatched || (e.Kind == "dispatch" && e.Line == "continue: at review fix after a blocking verification by D-1 (1 of 3)")
	}
	if task, err := l.Task(id); err != nil || task.Status != "stopped" || !dispatched || verifications != 1 {
		t.Fatalf("status %q (%v), dispatch %v, verifications %d; want stopped, the round's dispatch and one verification", task.Status, err, dispatched, verifications)
	}
}

// TestFixOKMarkedUserYes: a user answer whose first word is not a yes passes
// with the quota-yes mark, and the fix-round checks still apply after it. An
// unmarked user answer and any delegate answer that is not a yes are refused
// with the next step, even with a stray mark setting; a mark read error
// refuses the gate.
func TestFixOKMarkedUserYes(t *testing.T) {
	const plan = "continue T-1: review fix after a blocking verification (1 of 3)"
	const userRefusal = `continue: --fix-ok D-1 is not a yes: "b"; a fix round after a blocking verification needs a yes; if the user's words are a yes, mark them with anjir2 decision answer D-1 --by user --quota-yes`
	const delegateRefusal = `continue: --fix-ok D-1 is not a yes: "b"; a fix round after a blocking verification needs a yes; start the answer with yes`

	run := func(t *testing.T, answer, by, mark string, stop func(t *testing.T, repo, id string), breakSettings bool) (string, error) {
		t.Helper()
		testenv.TempDir(t)
		repo, id := quotaSeed(t, flow.TierReviewed)
		if stop == nil {
			stop = addVerifyStop
		}
		stop(t, repo, id)
		a, _ := fixContinueOn(t, repo, "D-1")
		if _, err := a.AddDecision(repo, fixStopQuestion, answer, by, ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
		if mark != "" {
			if err := openLedger(t, repo).SetSetting("quota-yes.D-1", mark); err != nil {
				t.Fatal(err)
			}
		}
		if breakSettings {
			dropSettingsTable(t, repo)
		}
		var out bytes.Buffer
		err := a.Continue(context.Background(), repo, id, true, flow.Lane{}, &out)
		return out.String(), err
	}
	passes := func(t *testing.T, out string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("Continue: %v", err)
		}
		if got := strings.TrimSpace(out); got != plan {
			t.Fatalf("printed %q, want %q", got, plan)
		}
	}
	refuses := func(t *testing.T, want, out string, err error) {
		t.Helper()
		if err == nil || err.Error() != want || out != "" {
			t.Fatalf("Continue = %v, printed %q; want %q and no plan", err, out, want)
		}
	}

	t.Run("a marked user answer passes", func(t *testing.T) {
		out, err := run(t, "b", "user", "user", nil, false)
		passes(t, out, err)
	})
	t.Run("an unmarked user answer names the mark", func(t *testing.T) {
		out, err := run(t, "b", "user", "", nil, false)
		refuses(t, userRefusal, out, err)
	})
	t.Run("a mark of another value does not pass", func(t *testing.T) {
		out, err := run(t, "b", "user", "delegate", nil, false)
		refuses(t, userRefusal, out, err)
	})
	t.Run("a delegate answer without a mark", func(t *testing.T) {
		out, err := run(t, "b", "delegate", "", nil, false)
		refuses(t, delegateRefusal, out, err)
	})
	t.Run("a delegate answer with a stray mark", func(t *testing.T) {
		out, err := run(t, "b", "delegate", "user", nil, false)
		refuses(t, delegateRefusal, out, err)
	})
	t.Run("the user's first-word yes still passes", func(t *testing.T) {
		out, err := run(t, "ya", "user", "", nil, false)
		passes(t, out, err)
	})
	t.Run("a delegate's first-word yes still passes", func(t *testing.T) {
		out, err := run(t, "yes", "delegate", "", nil, false)
		passes(t, out, err)
	})
	t.Run("a marked yes after the round is spent", func(t *testing.T) {
		out, err := run(t, "b", "user", "user", addSpentStop, false)
		refuses(t, spent, out, err)
	})
	t.Run("a marked yes on a ready task", func(t *testing.T) {
		out, err := run(t, "b", "user", "user", readyAfter(addVerifyStop), false)
		refuses(t, readyRefusal, out, err)
	})
	t.Run("a mark read error refuses", func(t *testing.T) {
		out, err := run(t, "b", "user", "", nil, true)
		if err == nil || !strings.Contains(err.Error(), "settings") || out != "" {
			t.Fatalf("Continue = %v, printed %q; want the settings read error and no plan", err, out)
		}
	})
}

// fixContinueOn builds a continue's App on the fake herdr with the fix answer
// set, the way sizeContinueOn builds one, and returns the fake too.
func fixContinueOn(t *testing.T, repo, fixOK string) (*app.App, *resumeHerdr) {
	t.Helper()
	f := &resumeHerdr{fakeHerdr: &fakeHerdr{t: t, repo: repo}, alive: true}
	return app.New(app.Opts{
		Herdr: f, HerdrBin: noRealHerdr, Stderr: &bytes.Buffer{},
		Quota: newQuotaRead(map[string]int{"pi/test/model": 90}, nil),
		FixOK: fixOK, SkipOverrideGuard: true,
		HarnessOverrides: filepath.Join(t.TempDir(), "none.toml"),
	}), f
}
