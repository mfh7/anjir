package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// TestCmdContinuePassesFixOK: --fix-ok is allowed without a lane flag,
// reaches the App's answer and the detached child's argv, and the usage text
// and the help name it.
func TestCmdContinuePassesFixOK(t *testing.T) {
	for _, want := range []string{"[--size-ok D-n] [--fix-ok D-n] [--findings <file>]", "--fix-ok D-n gives a task stopped by a blocking verification one fix round", "(question: fix: continue T-n:)"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q", want)
		}
	}
	if !strings.HasSuffix(usageContinue, "[--size-ok D-n] [--fix-ok D-n] [--findings <file>] [--to-branch <name>] [--onto-branch <name>]") {
		t.Errorf("usageContinue = %q, want --onto-branch last, after --to-branch", usageContinue)
	}
	t.Run("inline", func(t *testing.T) {
		t.Chdir(initRepo(t))
		f := &fakeContinue{}
		withContinueApp(t, func(opts app.Opts) appContinuer { f.opts = opts; return f })
		if err := cmdContinue(context.Background(), []string{"T-1", "--fix-ok", " D-2 "}); err != nil {
			t.Fatalf("cmdContinue: %v", err)
		}
		if f.opts.FixOK != "D-2" {
			t.Fatalf("fix-ok = %q, want D-2", f.opts.FixOK)
		}
	})
	t.Run("detach", func(t *testing.T) {
		t.Chdir(initRepo(t))
		det := withContinueDetach(t)
		withContinueApp(t, func(app.Opts) appContinuer {
			t.Error("the detached continue ran the task inline")
			return &fakeContinue{}
		})
		if err := cmdContinue(context.Background(), []string{"T-1", "--fix-ok", "D-2", "--detach"}); err != nil {
			t.Fatalf("cmdContinue: %v", err)
		}
		if !slices.Contains(det.argv, "--fix-ok=D-2") || det.opts.FixOK != "D-2" {
			t.Fatalf("child argv = %q, fix-ok %q; want --fix-ok=D-2", det.argv, det.opts.FixOK)
		}
	})
}

// TestCmdContinueFindings: --findings reaches the App and the detached child
// as an absolute path, and is a usage error without --fix-ok or together with
// a landing, size or reviewer flag.
func TestCmdContinueFindings(t *testing.T) {
	repo := initRepo(t)
	t.Chdir(repo)
	findingsPath := filepath.Join(repo, "findings.md")
	if err := os.WriteFile(findingsPath, []byte("outside findings"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Run("inline", func(t *testing.T) {
		f := &fakeContinue{}
		withContinueApp(t, func(opts app.Opts) appContinuer { f.opts = opts; return f })
		if err := cmdContinue(context.Background(), []string{"T-1", "--fix-ok", "D-2", "--findings", "findings.md"}); err != nil {
			t.Fatalf("cmdContinue: %v", err)
		}
		if f.opts.Findings != findingsPath || f.opts.FixOK != "D-2" {
			t.Fatalf("opts findings = %q, fix-ok = %q; want %q and D-2", f.opts.Findings, f.opts.FixOK, findingsPath)
		}
	})
	t.Run("detach absolute path", func(t *testing.T) {
		det := withContinueDetach(t)
		withContinueApp(t, func(app.Opts) appContinuer {
			t.Error("the detached continue ran the task inline")
			return &fakeContinue{}
		})
		if err := cmdContinue(context.Background(), []string{"T-1", "--fix-ok", "D-2", "--findings", "findings.md", "--detach"}); err != nil {
			t.Fatalf("cmdContinue: %v", err)
		}
		if !slices.Contains(det.argv, "--findings="+findingsPath) || det.opts.Findings != findingsPath {
			t.Fatalf("child argv = %q, findings %q; want --findings=%s", det.argv, det.opts.Findings, findingsPath)
		}
		if !slices.Contains(det.argv, "--fix-ok=D-2") {
			t.Fatalf("child argv = %q, want --fix-ok=D-2", det.argv)
		}
	})
	t.Run("forbidden pairs", func(t *testing.T) {
		cases := []struct {
			name string
			args []string
		}{
			{"without fix-ok", []string{"T-1", "--findings", findingsPath}},
			{"to-branch", []string{"T-1", "--fix-ok", "D-2", "--findings", findingsPath, "--to-branch", "feature/x"}},
			{"onto-branch", []string{"T-1", "--fix-ok", "D-2", "--findings", findingsPath, "--onto-branch", "feature/x"}},
			{"size-ok", []string{"T-1", "--fix-ok", "D-2", "--findings", findingsPath, "--size-ok", "D-3"}},
			{"reviewer harness", []string{"T-1", "--fix-ok", "D-2", "--findings", findingsPath, "--reviewer-harness", "pi"}},
			{"reviewer model", []string{"T-1", "--fix-ok", "D-2", "--findings", findingsPath, "--reviewer-model", "m"}},
			{"reviewer effort", []string{"T-1", "--fix-ok", "D-2", "--findings", findingsPath, "--reviewer-effort", "high"}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				withContinueApp(t, func(app.Opts) appContinuer {
					t.Error("the App was built for a command line that must fail")
					return &fakeContinue{}
				})
				if err := cmdContinue(context.Background(), tc.args); err == nil || err.Error() != usageContinue {
					t.Fatalf("cmdContinue(%q) = %v, want %q", tc.args, err, usageContinue)
				}
			})
		}
	})
}
