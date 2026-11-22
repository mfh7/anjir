package app_test

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// builtinQuotaApp is rosterRepo's App with q as Opts.BuiltinQuota, in place of
// the project's quota_cmd.
func builtinQuotaApp(t *testing.T, f *fakeHerdr, stderr io.Writer, q quota.Reader) *app.App {
	t.Helper()
	return app.New(app.Opts{
		Herdr: f, HerdrBin: noRealHerdr, Stderr: stderr, SkipOverrideGuard: true,
		HarnessOverrides: filepath.Join(t.TempDir(), "none.toml"), BuiltinQuota: q,
	})
}

// TestRunBuiltinQuotaFallsBack: the per-user built-in reader decides QCHK1's
// rules when the project has no quota_cmd, so a writer lane it reports at 0
// percent falls back in roster order; with a project quota_cmd the built-in
// reader is never read.
func TestRunBuiltinQuotaFallsBack(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1")+rosterLane("pi", "m2"), &stderr)
	q := newQuotaRead(map[string]int{"claude/m1": 0, "pi/m2": 80}, nil)
	a := builtinQuotaApp(t, f, &stderr, q)
	f.onRun = workerCommitsAndReports(t, a, repo)

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Builtin", Prompt: "work", Harness: "claude", Model: "m1"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Harness != "pi" || runs[0].Model != "m2" {
		t.Fatalf("runs = %+v, want one run on pi/m2", runs)
	}
	if want := "quota: claude/m1 has 0 percent left; falling back in roster order to pi/m2\n"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
	if q.reads["claude/m1"] == 0 || q.reads["pi/m2"] == 0 {
		t.Errorf("reads = %v, want both lanes read through the built-in reader", q.reads)
	}

	stderr.Reset()
	_, f2, repo2 := rosterRepo(t, quotaScript(t, `echo 80`), rosterLane("claude", "m1")+rosterLane("pi", "m2"), &stderr)
	builtin := newQuotaRead(map[string]int{"claude/m1": 0}, nil)
	a2 := builtinQuotaApp(t, f2, &stderr, builtin)
	f2.onRun = workerCommitsAndReports(t, a2, repo2)
	if _, err := a2.Run(context.Background(), repo2, flow.Request{Title: "Project", Prompt: "work", Harness: "claude", Model: "m1"}); err != nil {
		t.Fatalf("Run with a project quota_cmd: %v", err)
	}
	if len(builtin.reads) != 0 {
		t.Errorf("reads = %v, want none: the project quota_cmd wins", builtin.reads)
	}
}
