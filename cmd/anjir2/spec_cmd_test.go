package main

import (
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// fakeRunApp is an appRunner a test decides the answer of; it records the
// request cmdRun built.
type fakeRunApp struct {
	req  flow.Request
	opts app.Opts
	id   string
	err  error
}

func (f *fakeRunApp) Run(_ context.Context, _ string, req flow.Request) (string, error) {
	f.req = req
	return f.id, f.err
}

// withRunApp replaces the App cmdRun builds for the rest of the test, so the
// command can be driven in process without a herdr.
func withRunApp(t *testing.T) *fakeRunApp {
	t.Helper()
	f := &fakeRunApp{id: "T-1"}
	saved := runApp
	runApp = func(opts app.Opts) appRunner {
		f.opts = opts
		return f
	}
	t.Cleanup(func() { runApp = saved })
	return f
}

// TestRunTierSpecReachesApp: --tier spec parses and reaches app.Run with the
// spec tier and the forced reason.
func TestRunTierSpecReachesApp(t *testing.T) {
	f := withRunApp(t)
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	t.Chdir(repo)

	if err := cmdRun(context.Background(), []string{"build it", "--tier", "spec"}); err != nil {
		t.Fatalf("cmdRun: %v", err)
	}
	if f.req.Tier != flow.TierSpec {
		t.Fatalf("tier = %q, want spec", f.req.Tier)
	}
	if f.req.TierReason != "set with --tier" {
		t.Fatalf("tier reason = %q, want the forced reason", f.req.TierReason)
	}
	if f.req.Prompt != "build it" {
		t.Fatalf("prompt = %q, want the task text", f.req.Prompt)
	}
}

// TestRunMultiSessionFactReachesApp: --facts multi-session reaches app.Run with
// the spec tier, as the tier rule decides.
func TestRunMultiSessionFactReachesApp(t *testing.T) {
	f := withRunApp(t)
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	t.Chdir(repo)

	if err := cmdRun(context.Background(), []string{"build it", "--facts", "multi-session"}); err != nil {
		t.Fatalf("cmdRun: %v", err)
	}
	if f.req.Tier != flow.TierSpec {
		t.Fatalf("tier = %q, want spec", f.req.Tier)
	}
	if f.req.TierReason == "" || f.req.TierReason == "set with --tier" {
		t.Fatalf("tier reason = %q, want the fact's reason", f.req.TierReason)
	}
}

// TestRunUsageNamesSpec: the run usage line and the top-level help both name
// the spec tier.
func TestRunUsageNamesSpec(t *testing.T) {
	err := cmdRun(context.Background(), nil)
	if err == nil || !strings.Contains(err.Error(), "--tier one-shot|reviewed|spec") {
		t.Fatalf("usage error = %v, want it to name the three tiers", err)
	}
	if !strings.Contains(usage, "--tier one-shot|reviewed|spec") {
		t.Fatalf("top-level usage does not name the spec tier:\n%s", usage)
	}
}

// TestRunFixHoldFlag: --fix-hold reaches the request; without it the hold is
// off.
func TestRunFixHoldFlag(t *testing.T) {
	t.Run("with the flag", func(t *testing.T) {
		f := withRunApp(t)
		repo := initRepo(t)
		writeProject(t, repo, "true", t.TempDir())
		t.Chdir(repo)
		if err := cmdRun(context.Background(), []string{"build it", "--fix-hold"}); err != nil {
			t.Fatalf("cmdRun: %v", err)
		}
		if !f.req.FixHold {
			t.Fatal("FixHold = false, want true with --fix-hold")
		}
	})
	t.Run("without the flag", func(t *testing.T) {
		f := withRunApp(t)
		repo := initRepo(t)
		writeProject(t, repo, "true", t.TempDir())
		t.Chdir(repo)
		if err := cmdRun(context.Background(), []string{"build it"}); err != nil {
			t.Fatalf("cmdRun: %v", err)
		}
		if f.req.FixHold {
			t.Fatal("FixHold = true, want false without --fix-hold")
		}
	})
}
