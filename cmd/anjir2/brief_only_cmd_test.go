package main

import (
	"context"
	"testing"
)

// TestBriefOnlyWithFixedRefused: run refuses --brief-only with --brief-fixed
// before any App runs, since --brief-fixed skips the one round --brief-only
// runs.
func TestBriefOnlyWithFixedRefused(t *testing.T) {
	f := withRunApp(t)
	briefRepo(t)
	if got := runErrText(t, "work", "--brief-only", "--brief-fixed", "T-1"); got != briefOnlyWithFixed {
		t.Fatalf("run error = %q, want %q", got, briefOnlyWithFixed)
	}
	if f.req.Prompt != "" {
		t.Fatalf("the App ran with %+v", f.req)
	}
}

// TestRunBriefOnlyReachesApp: --brief-only reaches app.Run as the request's
// BriefOnly; a run without it keeps BriefOnly false.
func TestRunBriefOnlyReachesApp(t *testing.T) {
	f := withRunApp(t)
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	t.Chdir(repo)

	if err := cmdRun(context.Background(), []string{"build it", "--brief-only"}); err != nil {
		t.Fatalf("cmdRun: %v", err)
	}
	if !f.req.BriefOnly {
		t.Fatal("BriefOnly = false, want true with --brief-only")
	}
	if err := cmdRun(context.Background(), []string{"build it"}); err != nil {
		t.Fatalf("cmdRun: %v", err)
	}
	if f.req.BriefOnly {
		t.Fatal("BriefOnly = true, want false without --brief-only")
	}
}
