package main

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// withResultOut replaces the terminal check of the result line for the rest of
// the test with a fixed writer (nil stands for stdout that is no terminal).
func withResultOut(t *testing.T, w io.Writer) {
	t.Helper()
	saved := resultOut
	resultOut = func() io.Writer { return w }
	t.Cleanup(func() { resultOut = saved })
}

// TestResultOutReachesRunContinueAndResume: run, continue and resume pass the
// writer resultOut gives to the App they build, and nil when stdout is no
// terminal, so a shell pane can be printed to and a detached child cannot.
func TestResultOutReachesRunContinueAndResume(t *testing.T) {
	for _, tc := range []struct {
		name string
		w    io.Writer
	}{
		{"terminal", &bytes.Buffer{}},
		{"no terminal", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withResultOut(t, tc.w)

			run := withRunApp(t)
			repo := initRepo(t)
			writeProject(t, repo, "true", t.TempDir())
			t.Chdir(repo)
			if err := cmdRun(context.Background(), []string{"build it"}); err != nil {
				t.Fatalf("cmdRun: %v", err)
			}
			if run.opts.ResultOut != tc.w {
				t.Errorf("run ResultOut = %v, want %v", run.opts.ResultOut, tc.w)
			}

			cont := &fakeContinue{}
			withContinueApp(t, func(opts app.Opts) appContinuer { cont.opts = opts; return cont })
			if err := cmdContinue(context.Background(), []string{"T-1"}); err != nil {
				t.Fatalf("cmdContinue: %v", err)
			}
			if cont.opts.ResultOut != tc.w {
				t.Errorf("continue ResultOut = %v, want %v", cont.opts.ResultOut, tc.w)
			}

			res := &fakeResume{}
			withResumeApp(t, func(opts app.Opts) appResumer { res.opts = opts; return res })
			isolateGitConfig(t)
			if code := execute([]string{"resume", "T-1"}); code != 0 {
				t.Fatalf("execute(resume T-1) = %d, want 0", code)
			}
			if res.opts.ResultOut != tc.w {
				t.Errorf("resume ResultOut = %v, want %v", res.opts.ResultOut, tc.w)
			}
		})
	}
}
