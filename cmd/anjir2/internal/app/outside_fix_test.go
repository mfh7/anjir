package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/report"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// heldReadyFixSuffix is the held ready task's added way on in the fix answer
// refusal.
const heldReadyFixSuffix = "; a held ready task takes one fix round after a review outside anjir2 with --fix-ok D-n --findings <file>"

// heldRequest marks the stored request of task id as held.
func heldRequest(t *testing.T, repo, id string) {
	t.Helper()
	l := openLedger(t, repo)
	encoded, worktree, ok, err := l.TaskRequest(id)
	if err != nil || !ok {
		t.Fatalf("TaskRequest: %v, ok %v", err, ok)
	}
	var r flow.Request
	if err := json.Unmarshal([]byte(encoded), &r); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	r.Hold = true
	out, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("encode request: %v", err)
	}
	if err := l.SetTaskRequest(id, string(out), worktree); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
}

// addHeldReady makes T-1 a held ready task: its request holds, it carries a
// held-ready event at the worktree HEAD and its status is ready.
func addHeldReady(t *testing.T, repo, id string) {
	t.Helper()
	heldRequest(t, repo, id)
	l := openLedger(t, repo)
	_, worktree, ok, err := l.TaskRequest(id)
	if err != nil || !ok {
		t.Fatalf("TaskRequest: %v, ok %v", err, ok)
	}
	sha := git(t, worktree, "rev-parse", "HEAD")
	if err := l.AddEvent(id, "merge", "ready: held "+sha+", continue lands it as a squash commit"); err != nil {
		t.Fatalf("AddEvent merge: %v", err)
	}
	if err := l.SetStatus(id, "ready"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
}

// heldReadyAfter is the stop, then the task set ready as a held task.
func heldReadyAfter(stop func(t *testing.T, repo, id string)) func(t *testing.T, repo, id string) {
	return func(t *testing.T, repo, id string) {
		t.Helper()
		stop(t, repo, id)
		addHeldReady(t, repo, id)
	}
}

// findingsContinueOn builds a continue's App with the fix answer and the
// findings file path set.
func findingsContinueOn(t *testing.T, repo, fixOK, findings string) (*app.App, *resumeHerdr) {
	t.Helper()
	f := &resumeHerdr{fakeHerdr: &fakeHerdr{t: t, repo: repo}, alive: true}
	return app.New(app.Opts{
		Herdr: f, HerdrBin: noRealHerdr, Stderr: &bytes.Buffer{},
		Quota: newQuotaRead(map[string]int{"pi/test/model": 90}, nil),
		FixOK: fixOK, Findings: findings, SkipOverrideGuard: true,
		HarnessOverrides: filepath.Join(t.TempDir(), "none.toml"),
	}), f
}

// writeFindingsFile writes data to a fresh findings file and returns its path.
func writeFindingsFile(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "findings.md")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write findings: %v", err)
	}
	return path
}

// wantContinueFindingsRefused runs a dry continue and fails unless it refused
// with want and wrote nothing.
func wantContinueFindingsRefused(t *testing.T, a *app.App, repo, id, want string) {
	t.Helper()
	before := taskState(t, repo, id)
	inbox := filepath.Join(repo, ".anjir2", "inbox")
	reports := len(report.ReviewerReports(inbox, id))
	var out bytes.Buffer
	err := a.Continue(context.Background(), repo, id, true, flow.Lane{}, &out)
	if err == nil || !strings.Contains(err.Error(), want) || out.Len() != 0 {
		t.Fatalf("Continue = %v, printed %q; want an error containing %q and no plan", err, out.String(), want)
	}
	if after := taskState(t, repo, id); after != before {
		t.Fatalf("task after the refusal = %q, want %q unchanged", after, before)
	}
	if got := len(report.ReviewerReports(inbox, id)); got != reports {
		t.Fatalf("reviewer reports = %d, want the unchanged %d", got, reports)
	}
}

// TestContinueFindings: the findings file is refused when missing, blank, too
// large or not UTF-8; --findings is refused on a non-ready task; a decision
// that already backed either fix round is refused in both directions; a held
// ready task whose verification round is spent still has its answer checked;
// and a good call reaches the flow.
func TestContinueFindings(t *testing.T) {
	t.Run("file refusals", func(t *testing.T) {
		cases := []struct {
			name string
			data []byte
			want string
		}{
			{name: "missing", want: "cannot be read"},
			{name: "blank", data: []byte(" \t\n\n"), want: "is blank"},
			{name: "too large", data: bytes.Repeat([]byte("a"), app.NoteMaxBytes+1), want: "exceeds"},
			{name: "not UTF-8", data: []byte{0xff, 0xfe, 0xfd}, want: "not valid UTF-8"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				testenv.TempDir(t)
				repo, id := quotaSeed(t, flow.TierReviewed)
				addVerifyStop(t, repo, id)
				addHeldReady(t, repo, id)
				path := filepath.Join(t.TempDir(), "missing.md")
				if tc.name != "missing" {
					path = writeFindingsFile(t, tc.data)
				}
				a, _ := findingsContinueOn(t, repo, "D-1", path)
				if _, err := a.AddDecision(repo, fixStopQuestion, "yes", "user", ""); err != nil {
					t.Fatalf("AddDecision: %v", err)
				}
				wantContinueFindingsRefused(t, a, repo, id, tc.want)
			})
		}
	})

	t.Run("not a ready task", func(t *testing.T) {
		testenv.TempDir(t)
		repo, id := quotaSeed(t, flow.TierReviewed)
		addVerifyStop(t, repo, id)
		a, _ := findingsContinueOn(t, repo, "D-1", writeFindingsFile(t, []byte("outside findings")))
		if _, err := a.AddDecision(repo, fixStopQuestion, "yes", "user", ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
		wantContinueFindingsRefused(t, a, repo, id, "--findings goes only with a held ready task")
	})

	t.Run("verification round's decision reused by the outside round", func(t *testing.T) {
		testenv.TempDir(t)
		repo, id := quotaSeed(t, flow.TierReviewed)
		addSpentStop(t, repo, id)
		addHeldReady(t, repo, id)
		a, _ := findingsContinueOn(t, repo, "D-1", writeFindingsFile(t, []byte("outside findings")))
		if _, err := a.AddDecision(repo, fixStopQuestion, "yes", "user", ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
		wantContinueFindingsRefused(t, a, repo, id, "continue: --fix-ok D-1 already backed a fix round of T-1; ask again")
	})

	t.Run("outside round's decision reused by the verification round", func(t *testing.T) {
		testenv.TempDir(t)
		repo, id := quotaSeed(t, flow.TierReviewed)
		addVerifyStop(t, repo, id)
		if err := openLedger(t, repo).AddEvent(id, "dispatch", "continue: at review fix after an outside review by D-1 (1 of 3)"); err != nil {
			t.Fatalf("AddEvent dispatch: %v", err)
		}
		a, _ := findingsContinueOn(t, repo, "D-1", "")
		if _, err := a.AddDecision(repo, fixStopQuestion, "yes", "user", ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
		wantContinueFindingsRefused(t, a, repo, id, "continue: --fix-ok D-1 already backed a fix round of T-1; ask again")
	})

	t.Run("spent verification round without findings refuses spent first", func(t *testing.T) {
		testenv.TempDir(t)
		repo, id := quotaSeed(t, flow.TierReviewed)
		addSpentStop(t, repo, id)
		a, _ := findingsContinueOn(t, repo, "D-1", "")
		if _, err := a.AddDecision(repo, fixStopQuestion, "yes", "user", ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
		wantContinueFindingsRefused(t, a, repo, id, "its one fix round after a blocking verification is spent")
	})

	for _, tc := range []struct {
		name, fixOK, want string
		decide            func(t *testing.T, a *app.App, repo string)
	}{
		{
			name:  "answer is not a decision id",
			fixOK: "seven",
			want:  `continue: --fix-ok "seven" is not a decision id (use D-n)`,
		},
		{
			name:  "answer is not a yes",
			fixOK: "D-2",
			want:  `continue: --fix-ok D-2 is not a yes: "no"; a fix round after a blocking verification needs a yes`,
			decide: func(t *testing.T, a *app.App, repo string) {
				if _, err := a.AddDecision(repo, "other question", "yes", "user", ""); err != nil {
					t.Fatalf("AddDecision dummy: %v", err)
				}
				if _, err := a.AddDecision(repo, fixStopQuestion, "no", "user", ""); err != nil {
					t.Fatalf("AddDecision: %v", err)
				}
			},
		},
		{
			name:  "answer is the architect's",
			fixOK: "D-2",
			want:  "continue: --fix-ok D-2 was answered by architect; a fix round after a blocking verification needs the user's or a delegate's answer",
			decide: func(t *testing.T, a *app.App, repo string) {
				if _, err := a.AddDecision(repo, "other question", "yes", "user", ""); err != nil {
					t.Fatalf("AddDecision dummy: %v", err)
				}
				if _, err := a.AddDecision(repo, fixStopQuestion, "yes", "architect", ""); err != nil {
					t.Fatalf("AddDecision: %v", err)
				}
			},
		},
	} {
		t.Run("held ready task whose verification round is spent: "+tc.name, func(t *testing.T) {
			testenv.TempDir(t)
			repo, id := quotaSeed(t, flow.TierReviewed)
			addSpentStop(t, repo, id)
			addHeldReady(t, repo, id)
			a, _ := findingsContinueOn(t, repo, tc.fixOK, writeFindingsFile(t, []byte("outside findings")))
			if tc.decide != nil {
				tc.decide(t, a, repo)
			}
			wantContinueFindingsRefused(t, a, repo, id, tc.want)
		})
	}

	t.Run("a good call reaches the flow", func(t *testing.T) {
		testenv.TempDir(t)
		repo, id := quotaSeed(t, flow.TierReviewed)
		addVerifyStop(t, repo, id)
		addHeldReady(t, repo, id)
		a, _ := findingsContinueOn(t, repo, "D-1", writeFindingsFile(t, []byte("outside findings")))
		if _, err := a.AddDecision(repo, fixStopQuestion, "yes", "user", ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
		before := taskState(t, repo, id)
		var out bytes.Buffer
		if err := a.Continue(context.Background(), repo, id, true, flow.Lane{}, &out); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		want := "continue T-1: review fix after an outside review (1 of 3)"
		if got := strings.TrimSpace(out.String()); got != want {
			t.Fatalf("printed %q, want %q", got, want)
		}
		if after := taskState(t, repo, id); after != before {
			t.Fatalf("task after the dry run = %q, want %q unchanged", after, before)
		}
	})
}
