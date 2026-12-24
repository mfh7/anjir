package flow

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBriefFixBadDraft(t *testing.T) {
	const correctorReport = "I could not write the draft.\nThe fixed first line must not change."
	r := briefFixReq()
	r.Prompt = "fix x without a timeout"
	cases := []struct {
		name       string
		write      func(*testing.T, env, string)
		wantReport bool
	}{
		{
			name:       "missing",
			write:      func(*testing.T, env, string) {},
			wantReport: true,
		},
		{
			name: "empty",
			write: func(t *testing.T, e env, prompt string) {
				writeDraft(t, e, prompt, "")
			},
		},
		{
			name: "not a regular file",
			write: func(t *testing.T, e env, prompt string) {
				id := promptTaskID(t, prompt)
				if err := os.Mkdir(scratchBriefPath(e, id, briefCorrectedFile), 0o755); err != nil {
					t.Fatalf("make draft folder: %v", err)
				}
			},
		},
		{
			name: "over 128 KiB",
			write: func(t *testing.T, e env, prompt string) {
				writeDraft(t, e, prompt, strings.Repeat("a", 128<<10+1))
			},
		},
		{
			name: "unchanged",
			write: func(t *testing.T, e env, prompt string) {
				writeDraft(t, e, prompt, r.Prompt)
			},
		},
		{
			name: "unchanged except trailing newlines",
			write: func(t *testing.T, e env, prompt string) {
				writeDraft(t, e, prompt, r.Prompt+"\n\n")
			},
		},
		{
			name: "another first line",
			write: func(t *testing.T, e env, prompt string) {
				writeDraft(t, e, prompt, "a different first line\nsecond line")
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			withOther(&e)
			e.herdr.onRun = func(dir string, argv []string) {
				prompt := launchPrompt(argv)
				switch {
				case strings.Contains(prompt, reviewerMarker):
					writeReport(t, e, prompt, "reviewer", blockVerdict)
				case isBriefFixPrompt(prompt):
					tc.write(t, e, prompt)
					writeReport(t, e, prompt, "", correctorReport)
				default:
					t.Errorf("unexpected launch: %s", prompt)
				}
			}

			id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			if err == nil {
				t.Fatal("Run succeeded; want the bad draft to stop the task")
			}
			wantStatus(t, e.led, id, "stopped")
			if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != causeBrief {
				t.Fatalf("cause = %q, want %q", got, causeBrief)
			}
			encoded, _, ok, err := e.led.TaskRequest(id)
			if err != nil || !ok {
				t.Fatalf("TaskRequest = %q, %v, %v; want the stored request", encoded, ok, err)
			}
			if want := mustJSON(t, r); encoded != want {
				t.Fatalf("stored request = %s, want it byte for byte as before: %s", encoded, want)
			}
			escalate := eventLines(t, e.led, id, "escalate")
			if len(escalate) != 1 || !strings.HasPrefix(escalate[0], briefGaps) || strings.Contains(escalate[0], "\n") {
				t.Fatalf("escalate = %q, want one %q line", escalate, briefGaps)
			}
			if tc.wantReport {
				for _, want := range []string{"I could not write the draft.", "The fixed first line must not change."} {
					if !strings.Contains(escalate[0], want) {
						t.Fatalf("escalate = %q, want the corrector report part %q", escalate[0], want)
					}
				}
			}
			runs, err := e.led.Runs(id)
			if err != nil {
				t.Fatal(err)
			}
			for _, run := range runs {
				if run.Role == "code-writer" {
					t.Fatalf("runs = %+v, want no code-writer run", runs)
				}
			}
		})
	}
}

func TestBriefFixWorktreeChanged(t *testing.T) {
	r := briefFixReq()
	r.Prompt = "fix x without a timeout"
	draft := "fix x without a timeout\nwith details"
	cases := []struct {
		name    string
		change  func(*testing.T, env, string)
		wantErr string
	}{
		{
			name: "dirty worktree",
			change: func(t *testing.T, e env, dir string) {
				e.git.dirty = map[string]bool{dir: true}
			},
			wantErr: "worktree changed",
		},
		{
			name: "branch tip moved",
			change: func(t *testing.T, e env, dir string) {
				e.git.headFn = func(int) string { return "tip-moved" }
			},
			wantErr: "branch tip moved",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			withOther(&e)
			e.herdr.onRun = func(dir string, argv []string) {
				prompt := launchPrompt(argv)
				switch {
				case strings.Contains(prompt, reviewerMarker):
					writeReport(t, e, prompt, "reviewer", blockVerdict)
				case isBriefFixPrompt(prompt):
					writeDraft(t, e, prompt, draft)
					writeReport(t, e, prompt, "", "wrote the corrected brief")
					tc.change(t, e, dir)
				default:
					t.Errorf("unexpected launch: %s", prompt)
				}
			}

			id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			if err == nil {
				t.Fatal("Run succeeded; want the worktree check to stop the task")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %q, want it to contain %q", err, tc.wantErr)
			}
			wantStatus(t, e.led, id, "stopped")
			if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != causeBrief {
				t.Fatalf("cause = %q, want %q", got, causeBrief)
			}
			encoded, _, ok, err := e.led.TaskRequest(id)
			if err != nil || !ok {
				t.Fatalf("TaskRequest = %q, %v, %v; want the stored request", encoded, ok, err)
			}
			if want := mustJSON(t, r); encoded != want {
				t.Fatalf("stored request = %s, want it byte for byte as before: %s", encoded, want)
			}
		})
	}
}

func TestBriefFixCorrectorFails(t *testing.T) {
	cases := []struct {
		name       string
		setup      func(*testing.T, *env) context.Context
		wantClosed []string
	}{
		{
			name: "start failure",
			setup: func(t *testing.T, e *env) context.Context {
				e.herdr.waitFails = func(n int) error {
					if n == 2 || n == 3 {
						return errors.New("no agent")
					}
					return nil
				}
				return context.Background()
			},
			wantClosed: []string{"pane-2", "pane-3"},
		},
		{
			name: "timeout",
			setup: func(t *testing.T, e *env) context.Context {
				e.deps.WorkerTimeout = 20 * time.Millisecond
				return context.Background()
			},
			wantClosed: []string{"pane-2"},
		},
		{
			name: "provider block",
			setup: func(t *testing.T, e *env) context.Context {
				e.deps.APIBackoff = time.Nanosecond
				e.deps.StallAfter = 20 * time.Millisecond
				e.deps.APIError = func(string, string) (APIRecord, bool, error) {
					return APIRecord{ID: "b", Status: 429, Code: "usage_limit_reached"}, true, nil
				}
				return context.Background()
			},
			wantClosed: []string{"pane-2"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			withOther(&e)
			r := briefFixReq()
			r.Prompt = "fix x without a timeout"
			ctx := tc.setup(t, &e)
			e.herdr.onRun = func(dir string, argv []string) {
				prompt := launchPrompt(argv)
				switch {
				case strings.Contains(prompt, reviewerMarker):
					writeReport(t, e, prompt, "reviewer", blockVerdict)
				case isBriefFixPrompt(prompt):
					// No report: the corrector fails at its start or wait.
				default:
					t.Errorf("unexpected launch: %s", prompt)
				}
			}

			id, err := Run(ctx, e.deps, e.repo, e.project, r)
			if err == nil {
				t.Fatal("Run succeeded; want the corrector failure to stop the task")
			}
			wantStatus(t, e.led, id, "stopped")
			if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != causeBrief {
				t.Fatalf("cause = %q, want %q", got, causeBrief)
			}
			runs, err := e.led.Runs(id)
			if err != nil {
				t.Fatal(err)
			}
			var writerRun bool
			for _, run := range runs {
				if run.Role == "code-writer" {
					t.Fatalf("runs = %+v, want no code-writer run", runs)
				}
				if run.Role == briefWriterSeat {
					writerRun = true
					if run.Status != "stopped" {
						t.Fatalf("brief-writer run = %+v, want it ended as stopped", run)
					}
				}
			}
			if !writerRun {
				t.Fatalf("runs = %+v, want one brief-writer run", runs)
			}
			for _, pane := range tc.wantClosed {
				closedPane(t, e.herdr, pane)
			}
		})
	}

	t.Run("cancelled client", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		r := briefFixReq()
		r.Prompt = "fix x without a timeout"
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		e.deps.StallAfter = 20 * time.Millisecond
		e.deps.Activity = func(harness, dir string) (time.Time, error) {
			cancel()
			return time.Now(), nil
		}
		e.herdr.onRun = func(dir string, argv []string) {
			prompt := launchPrompt(argv)
			switch {
			case strings.Contains(prompt, reviewerMarker):
				writeReport(t, e, prompt, "reviewer", blockVerdict)
			case isBriefFixPrompt(prompt):
				// No report: the wait's context is cancelled.
			default:
				t.Errorf("unexpected launch: %s", prompt)
			}
		}

		id, err := Run(ctx, e.deps, e.repo, e.project, r)
		if err == nil {
			t.Fatal("Run succeeded; want the cancelled client to stop the task")
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want the cancelled error", err)
		}
		wantStatus(t, e.led, id, "stopped")
		causes := eventLines(t, e.led, id, "cause")
		if len(causes) != 1 || causes[0] == causeBrief {
			t.Fatalf("cause = %q, want a cancelled stop without cause %q", causes, causeBrief)
		}
		runs, err := e.led.Runs(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, run := range runs {
			if run.Role == briefWriterSeat && run.Status != "stopped" {
				t.Fatalf("brief-writer run = %+v, want it ended as stopped", run)
			}
		}
		closedPane(t, e.herdr, "pane-2")
	})
}

func TestBriefFixStoreFails(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	r := briefFixReq()
	r.Prompt = "fix x without a timeout"
	draft := "fix x without a timeout\nwith a test"
	calls := 0
	e.deps.storeRequest = func(id, requestJSON, worktree string) error {
		calls++
		if calls == 2 {
			return errors.New("disk full")
		}
		return e.led.SetTaskRequest(id, requestJSON, worktree)
	}
	reviews := 0
	e.herdr.onRun = func(dir string, argv []string) {
		prompt := launchPrompt(argv)
		switch {
		case strings.Contains(prompt, reviewerMarker):
			reviews++
			writeReport(t, e, prompt, "reviewer", blockVerdict)
		case isBriefFixPrompt(prompt):
			writeDraft(t, e, prompt, draft)
			writeReport(t, e, prompt, "", "wrote the corrected brief")
		default:
			t.Errorf("unexpected launch: %s", prompt)
		}
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err == nil {
		t.Fatal("Run succeeded; want the failed store to stop the task")
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != causeBrief {
		t.Fatalf("cause = %q, want %q", got, causeBrief)
	}
	if !strings.Contains(err.Error(), "brief gaps: ") || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("err = %q, want a brief gaps stop naming the store failure", err)
	}
	if reviews != 1 {
		t.Fatalf("reviewer launches = %d, want no second check after the failed store", reviews)
	}
	if calls != 2 {
		t.Fatalf("store calls = %d, want the initial store and the failed correction store", calls)
	}
	encoded, _, ok, err := e.led.TaskRequest(id)
	if err != nil || !ok {
		t.Fatalf("TaskRequest = %q, %v, %v; want the stored request", encoded, ok, err)
	}
	if want := mustJSON(t, r); encoded != want {
		t.Fatalf("stored request = %s, want it byte for byte as before: %s", encoded, want)
	}
}
