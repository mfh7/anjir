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
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// sizeStopQuestion is the question a size stop of T-1 leaves; sizeStopLine is
// the escalate line it records.
const (
	sizeStopQuestion = "size: continue T-1: keep it whole?"
	sizeStopLine     = "size: 700 changed lines (code and tests) over the ticket cap 600; split the ticket by testable behaviour; worktree kept at /tmp/wt/T-1"
)

// sizeContinueOn builds a continue's App on the fake herdr with the size answer
// set, the way quotaContinueOn builds one.
func sizeContinueOn(t *testing.T, repo, sizeOK string) *app.App {
	t.Helper()
	f := &resumeHerdr{fakeHerdr: &fakeHerdr{t: t, repo: repo}, alive: true}
	return app.New(app.Opts{
		Herdr: f, HerdrBin: noRealHerdr, Stderr: &bytes.Buffer{},
		Quota:  newQuotaRead(map[string]int{"pi/test/model": 90}, nil),
		SizeOK: sizeOK, SkipOverrideGuard: true,
		HarnessOverrides: filepath.Join(t.TempDir(), "none.toml"),
	})
}

// addSizeStop makes the task's newest stop its size check: a "tested"
// checkpoint at the worktree HEAD, an unset cause and the size escalate line.
func addSizeStop(t *testing.T, repo, id string) {
	t.Helper()
	l := openLedger(t, repo)
	_, worktree, ok, err := l.TaskRequest(id)
	if err != nil || !ok {
		t.Fatalf("TaskRequest: %v, ok %v", err, ok)
	}
	cp := fmt.Sprintf(`{"stage":"tested","sha":%q,"harness":"pi","model":"test/model"}`, git(t, worktree, "rev-parse", "HEAD"))
	if err := l.AddEvent(id, "checkpoint", cp); err != nil {
		t.Fatalf("AddEvent checkpoint: %v", err)
	}
	addStopLine(t, l, id, sizeStopLine)
}

// addFlowStop makes the task's newest stop an unset flow stop that is not the
// size check.
func addFlowStop(t *testing.T, repo, id string) {
	t.Helper()
	addStopLine(t, openLedger(t, repo), id, "scope: 3 lines changed outside the ticket's scope; worktree kept at /tmp/wt/T-1")
}

// addStopLine records an unset cause and its escalate line.
func addStopLine(t *testing.T, l *ledger.Ledger, id, line string) {
	t.Helper()
	for _, ev := range []struct{ kind, line string }{{"cause", "unset"}, {"escalate", line}} {
		if err := l.AddEvent(id, ev.kind, ev.line); err != nil {
			t.Fatalf("AddEvent %s: %v", ev.kind, err)
		}
	}
}

// TestContinueSizeOKMarksUsed: a yes to the size question continues the task
// stopped by its size and is marked used with the task; a second continue of
// the same stopped state finds it used.
func TestContinueSizeOKMarksUsed(t *testing.T) {
	testenv.TempDir(t)
	repo, id := quotaSeed(t, flow.TierOneShot)
	addSizeStop(t, repo, id)
	a := sizeContinueOn(t, repo, "D-1")
	if _, err := a.AddDecision(repo, sizeStopQuestion, "ya", "user", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}

	if err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if v, ok := settingOfRepo(t, repo, "size-ok.D-1"); !ok || v != "T-1" {
		t.Fatalf("size-ok.D-1 = %q, %v; want T-1", v, ok)
	}

	if err := openLedger(t, repo).SetStatus(id, "stopped"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "already used by T-1") {
		t.Fatalf("second Continue error = %v, want the used answer", err)
	}
}

// TestContinueSizeOKRefusals: an answer that is not this continue's question,
// or not the user's or a delegate's, is refused; a flow stop that is not the
// size check refuses a good answer; an outside stop admits it; a dry run marks
// nothing.
func TestContinueSizeOKRefusals(t *testing.T) {
	cases := []struct {
		name     string
		stop     func(t *testing.T, repo, id string)
		question string
		by       string
		dry      bool
		want     string
		plan     string
		marked   string
	}{
		{name: "the question of another command", stop: addSizeStop, by: "user", want: "is not the size question of this continue", question: `size: run "Quota continue": over the cap?`},
		{name: "an architect's answer", stop: addSizeStop, by: "architect", question: sizeStopQuestion, want: "was answered by architect"},
		{name: "an outside stop admits the answer", by: "delegate", question: sizeStopQuestion, plan: "gate after the written checkpoint", marked: "T-1"},
		{name: "a flow stop refuses it", stop: addFlowStop, by: "user", question: sizeStopQuestion, want: "--size-ok continues only a size stop or an outside stop"},
		{name: "a dry run marks nothing", stop: addSizeStop, by: "user", question: sizeStopQuestion, dry: true, plan: "land after the tested checkpoint"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testenv.TempDir(t)
			repo, id := quotaSeed(t, flow.TierOneShot)
			if tc.stop != nil {
				tc.stop(t, repo, id)
			}
			a := sizeContinueOn(t, repo, "D-1")
			if _, err := a.AddDecision(repo, tc.question, "yes", tc.by, ""); err != nil {
				t.Fatalf("AddDecision: %v", err)
			}
			var out bytes.Buffer
			err := a.Continue(context.Background(), repo, id, tc.dry, flow.Lane{}, &out)
			switch {
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Fatalf("Continue error = %v, want %q", err, tc.want)
			case tc.want == "" && err != nil:
				t.Fatalf("Continue: %v", err)
			case tc.plan != "" && !strings.Contains(out.String(), tc.plan):
				t.Fatalf("printed %q, want %q", out.String(), tc.plan)
			}
			if v, ok := settingOfRepo(t, repo, "size-ok.D-1"); v != tc.marked || ok != (tc.marked != "") {
				t.Fatalf("size-ok.D-1 = %q, %v; want %q", v, ok, tc.marked)
			}
		})
	}
}

// TestContinueSizeOKByArchitect: a continue reads [size] architect_ok from the
// project: with it the architect's yes to the size question continues the task
// stopped by its size (a dry run, which checks the answer and marks nothing);
// without it the same answer is refused.
func TestContinueSizeOKByArchitect(t *testing.T) {
	for _, allowed := range []bool{true, false} {
		name := "refused without the setting"
		if allowed {
			name = "admitted with the setting"
		}
		t.Run(name, func(t *testing.T) {
			testenv.TempDir(t)
			repo, id := quotaSeed(t, flow.TierOneShot)
			addSizeStop(t, repo, id)
			if allowed {
				path := filepath.Join(repo, ".anjir2", "project.toml")
				body, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, append(body, []byte("[size]\narchitect_ok = true\n")...), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			a := sizeContinueOn(t, repo, "D-1")
			if _, err := a.AddDecision(repo, sizeStopQuestion, "OK. keep it whole", "architect", ""); err != nil {
				t.Fatalf("AddDecision: %v", err)
			}
			var out bytes.Buffer
			err := a.Continue(context.Background(), repo, id, true, flow.Lane{}, &out)
			if allowed {
				if err != nil {
					t.Fatalf("Continue: %v", err)
				}
				if !strings.Contains(out.String(), "land after the tested checkpoint") {
					t.Fatalf("printed %q, want the land plan", out.String())
				}
			} else if err == nil || !strings.Contains(err.Error(), "--size-ok D-1 was answered by architect") {
				t.Fatalf("Continue error = %v, want the architect refusal", err)
			}
			if v, ok := settingOfRepo(t, repo, "size-ok.D-1"); ok {
				t.Fatalf("size-ok.D-1 = %q after a dry run, want unset", v)
			}
		})
	}
}
