package app

import (
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// sizeOKQuestion is the question a run titled title asks before its diff goes
// over the [size] ticket cap.
func sizeOKQuestion(title string) string {
	return runSizePrefix(title) + " 700 changed lines over the cap 600?"
}

// TestCheckSizeOK: a blank flag is no answer; a missing, open, architect-wrong,
// wrongly asked, refused or used decision is refused with its own text; the
// user's yes and a delegate's yes pass and return the decision id.
func TestCheckSizeOK(t *testing.T) {
	const title = "Over cap"
	question := sizeOKQuestion(title)
	tests := []struct {
		name    string
		setup   func(t *testing.T, l *ledger.Ledger) string
		want    int64
		wantErr string
	}{
		{
			name:  "a blank flag is no answer",
			setup: func(*testing.T, *ledger.Ledger) string { return "" },
			want:  0,
		},
		{
			name:    "a missing decision",
			setup:   func(*testing.T, *ledger.Ledger) string { return "D-9" },
			wantErr: "run: --size-ok D-9 does not exist",
		},
		{
			name: "an open decision",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				if _, err := l.AddOpenDecision(question, ""); err != nil {
					t.Fatal(err)
				}
				return "D-1"
			},
			wantErr: "run: --size-ok D-1 is not answered yet",
		},
		{
			name: "answered by the architect",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				if _, err := l.AddDecision(question, "yes", "architect", ""); err != nil {
					t.Fatal(err)
				}
				return "D-1"
			},
			wantErr: "run: --size-ok D-1 was answered by architect; going over the ticket cap needs the user's or a delegate's answer",
		},
		{
			name: "the question of another run",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				if _, err := l.AddDecision(sizeOKQuestion("Other"), "yes", "user", ""); err != nil {
					t.Fatal(err)
				}
				return "D-1"
			},
			wantErr: "run: --size-ok D-1 is not the size question of this run",
		},
		{
			name: "answered no",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				if _, err := l.AddDecision(question, "no, split it", "user", ""); err != nil {
					t.Fatal(err)
				}
				return "D-1"
			},
			wantErr: `run: --size-ok D-1 is not a yes: "no, split it"; going over the ticket cap needs a yes`,
		},
		{
			name: "an answer used before",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				if _, err := l.AddDecision(question, "yes", "user", ""); err != nil {
					t.Fatal(err)
				}
				if err := l.SetSetting(sizeOKKey(1), "T-3"); err != nil {
					t.Fatal(err)
				}
				return "D-1"
			},
			wantErr: "run: --size-ok D-1 is already used by T-3; every ticket over the cap needs its own answer",
		},
		{
			name: "the user's yes",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				if _, err := l.AddDecision(question, "yes, go over the cap", "user", ""); err != nil {
					t.Fatal(err)
				}
				return "D-1"
			},
			want: 1,
		},
		{
			name: "a delegate's yes",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				if _, err := l.AddDecision(question, "yes", "delegate", ""); err != nil {
					t.Fatal(err)
				}
				return "D-1"
			},
			want: 1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l, err := ledgerFor(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			a := New(Opts{SizeOK: tc.setup(t, l)})
			id, err := a.checkSizeOK(l, runSizePrefix(title), "run", false)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("checkSizeOK = %d, %v; want the refusal %q", id, err, tc.wantErr)
				}
				if id != 0 {
					t.Errorf("refused answer returned id %d, want 0", id)
				}
				return
			}
			if err != nil {
				t.Fatalf("checkSizeOK: %v", err)
			}
			if id != tc.want {
				t.Errorf("checkSizeOK = %d, want %d", id, tc.want)
			}
		})
	}
}

// sizeOverCapBrief is a brief whose size section estimates 700 changed lines,
// over the default ticket cap of 600.
const sizeOverCapBrief = "## Brief questions\n\n1 Goal: x\n\n## Size\n\nEstimate: 700 changed lines (code 400, tests 300)."

// TestRunSizeOKKeepsOverCapBrief: an estimate over the cap is let through by
// the user's answer, and the run stores the answer on the request and marks it
// used with the task id; without the flag the SIZE2 refusal stands, and a brief
// with no size section is refused whatever the flag says.
func TestRunSizeOKKeepsOverCapBrief(t *testing.T) {
	const title = "Over cap"
	answer := func(t *testing.T, l *ledger.Ledger) {
		t.Helper()
		if _, err := l.AddDecision(sizeOKQuestion(title), "yes", "user", ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
	}

	t.Run("kept by the answer", func(t *testing.T) {
		a, repo, _, _ := briefSetup(t, Opts{SizeOK: "D-1"}, "", func(l *ledger.Ledger) { answer(t, l) })
		id, err := a.Run(context.Background(), repo, flow.Request{Title: title, Prompt: sizeOverCapBrief})
		if err != nil && strings.Contains(err.Error(), "size: the estimate") {
			t.Fatalf("Run refused the brief over the cap: %v", err)
		}
		if id == "" {
			t.Fatalf("Run returned no task id (err %v)", err)
		}
		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		request, _, ok, err := l.TaskRequest(id)
		if err != nil {
			t.Fatal(err)
		}
		if !ok || !strings.Contains(request, `"SizeOK":"D-1"`) {
			t.Errorf("stored request = %q (ok %v), want SizeOK D-1", request, ok)
		}
		if got, ok, err := l.Setting(sizeOKKey(1)); err != nil || !ok || got != id {
			t.Errorf("setting %s = %q (ok %v, err %v), want the task id %s", sizeOKKey(1), got, ok, err, id)
		}
	})

	t.Run("no flag refuses the estimate", func(t *testing.T) {
		a, repo, _, _ := briefSetup(t, Opts{}, "", func(l *ledger.Ledger) { answer(t, l) })
		id, err := a.Run(context.Background(), repo, flow.Request{Title: title, Prompt: sizeOverCapBrief})
		want := "run: size: the estimate of 700 changed lines is over the ticket cap 600; split the ticket by testable behaviour"
		if err == nil || err.Error() != want {
			t.Fatalf("Run = %q, %v; want %q", id, err, want)
		}
		if id != "" || taskCount(t, repo) != 0 {
			t.Errorf("refused run left id %q and %d tasks, want none", id, taskCount(t, repo))
		}
	})

	t.Run("no size section is refused with the flag", func(t *testing.T) {
		a, repo, _, _ := briefSetup(t, Opts{SizeOK: "D-1"}, "", func(l *ledger.Ledger) { answer(t, l) })
		brief := "## Brief questions\n\n1 Goal: x\n"
		_, err := a.Run(context.Background(), repo, flow.Request{Title: title, Prompt: brief})
		want := `run: size: no "## Size" section with "Estimate: N changed lines"; every brief estimates its changed lines, code and tests`
		if err == nil || err.Error() != want {
			t.Fatalf("Run error = %v, want %q", err, want)
		}
		if n := taskCount(t, repo); n != 0 {
			t.Errorf("refused run left %d tasks, want none", n)
		}
	})
}
