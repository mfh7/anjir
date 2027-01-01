package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// piBOverrides writes a harness table whose [pi-b] is read as pi.
func piBOverrides(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "harnesses.toml")
	text := "[pi-b]\ncmd = \"pi-b\"\nprompt_args = [\"--\", \"{prompt}\"]\nkind = \"pi\"\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// piSession writes one pi session file for worktree wt under home with the
// given lines after pi's session header, modified at mtime.
func piSession(t *testing.T, home, wt string, mtime time.Time, lines ...string) {
	t.Helper()
	dir := filepath.Join(home, ".pi", "agent", "sessions", testenv.PiSessionDirName(wt))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	header := `{"type":"session","version":3,"id":"s1","timestamp":"2026-11-13T09:00:00Z","cwd":` + testenv.Quote(wt) + `}`
	path := filepath.Join(dir, "s.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(append([]string{header}, lines...), "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

// TestFlowDepsReadsHarnessKind: with [pi-b] kind = "pi", flowDeps reads a pi-b
// lane's activity and provider errors, writer and reviewer, from pi's session
// files; without the kind, pi-b stays unsupported.
func TestFlowDepsReadsHarnessKind(t *testing.T) {
	l, _, wt, home, _ := locEnv(t)
	mtime := locT0.Add(time.Minute)
	piSession(t, home, wt, mtime, `{"type":"message","id":"p1","timestamp":"2026-11-13T09:00:00Z","message":{"role":"assistant","stopReason":"error","responseId":"p1","errorMessage":"503: {\"code\":\"all_providers_failed\",\"message\":\"upstream unavailable\"}"}}`)

	d, err := New(Opts{HarnessOverrides: piBOverrides(t)}).flowDeps(l, t.TempDir(), config.Project{}, nil)
	if err != nil {
		t.Fatalf("flowDeps: %v", err)
	}
	if at, err := d.Activity("pi-b", wt); err != nil || !at.Equal(mtime) {
		t.Errorf("Activity(pi-b) = %v, %v; want %v", at, err, mtime)
	}
	since := locT0.Add(-time.Minute)
	for _, tc := range []struct {
		name string
		read func() (flow.APIRecord, bool, error)
	}{
		{"APIError", func() (flow.APIRecord, bool, error) { return d.APIError("pi-b", wt) }},
		{"ReviewerAPIError", func() (flow.APIRecord, bool, error) { return d.ReviewerAPIError("pi-b", wt, since) }},
		{"ReviewerAPIErrorIn", func() (flow.APIRecord, bool, error) { return d.ReviewerAPIErrorIn("", "pi-b", wt, since) }},
	} {
		r, ok, err := tc.read()
		if err != nil || !ok || r.ID != "p1" || r.Status != 503 || r.Code != "all_providers_failed" {
			t.Errorf("%s(pi-b) = %+v %v %v; want pi's record p1 503 all_providers_failed", tc.name, r, ok, err)
		}
	}

	plain, err := New(Opts{HarnessOverrides: filepath.Join(t.TempDir(), "none.toml")}).flowDeps(l, t.TempDir(), config.Project{}, nil)
	if err != nil {
		t.Fatalf("flowDeps: %v", err)
	}
	if _, _, err := plain.APIError("pi-b", wt); err == nil || !strings.Contains(err.Error(), `harness "pi-b": not supported`) {
		t.Errorf("APIError(pi-b) without kind: err %v, want not supported", err)
	}
}

// TestRunTokensReadsHarnessKind: a pi-b run is measured from pi's session
// files, and a pi run and a pi-b run over the same call count it once; without
// the kind the pi-b run is not supported.
func TestRunTokensReadsHarnessKind(t *testing.T) {
	l, _, wt, home, _ := locEnv(t)
	piSession(t, home, wt, locT0, `{"type":"message","id":"u1","timestamp":"2026-11-13T09:00:00Z","message":{"role":"assistant","model":"m1","usage":{"input":7,"output":0,"cacheRead":0,"cacheWrite":0}}}`)
	table, err := harness.Load(piBOverrides(t))
	if err != nil {
		t.Fatal(err)
	}
	start := locT0.Add(-time.Hour).Format(time.RFC3339Nano)
	runs := []ledger.Run{
		{Role: "code-writer", Harness: "pi-b", Model: "m1", StartedAt: start},
		{Role: "code-reviewer", Harness: "pi", Model: "m1", StartedAt: start},
	}
	out := runTokens(usageLocator(l, config.Project{}), harnessKind(table), wt, ledger.Task{ID: "T-204"}, runs, locT0.Add(time.Hour))
	if out[0].Err != "" || out[0].Input != 7 || out[1].Err != "" || out[1].Input != 0 {
		t.Errorf("runTokens = %+v; want 7 input on the pi-b run and the call counted once", out)
	}
	out = runTokens(usageLocator(l, config.Project{}), harnessKind(nil), wt, ledger.Task{ID: "T-204"}, runs[:1], locT0.Add(time.Hour))
	if !strings.Contains(out[0].Err, `harness "pi-b" is not supported`) {
		t.Errorf("runTokens without kind = %+v; want not supported", out)
	}
}
