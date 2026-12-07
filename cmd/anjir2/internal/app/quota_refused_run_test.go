package app_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// refusedReader is a built-in reader whose openai endpoint answers status to
// every read, with the Codex rollouts under sessions ("" for none), and whose
// kenari lane reads 80 percent. sources and s give the openai credentials of
// the case: the lane's own built-in source, a login borrowed through
// try_first, or a quota.toml table.
func refusedReader(t *testing.T, status int, s quota.Settings, sources quota.Builtins, sessions string) *quota.Builtin {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	kenari := func(_ context.Context, c quota.Credential) ([]quota.Line, error) {
		return []quota.Line{{Lane: "kenari", Account: c.Account, Window: "1wk", Used: 20, Limit: 100, HasUsed: true, Source: "api"}}, nil
	}
	sources["kenari"] = map[string]quota.CredentialSource{"pi": {Env: "KENARI_PI"}}
	return &quota.Builtin{
		Settings: s,
		Sources:  sources,
		Fetchers: map[string]quota.Fetcher{"openai": quota.OpenAIFetcher(srv.Client(), srv.URL, sessions), "kenari": kenari},
		Getenv:   func(string) string { return "token" },
	}
}

// loginFile writes a login file whose token is at "token" and returns its
// source: an openai key from the environment is an API key and has no plan
// quota, so a login is a file.
func loginFile(t *testing.T) quota.CredentialSource {
	t.Helper()
	path := filepath.Join(t.TempDir(), "auth.json")
	if err := os.WriteFile(path, []byte(`{"token":"t"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return quota.CredentialSource{File: path, Token: "token"}
}

// ownOpenAI is the codex lane's own built-in openai source.
func ownOpenAI(t *testing.T) quota.Builtins {
	return quota.Builtins{"openai": {"codex": loginFile(t)}}
}

// runRefusedCase runs a roster of first and pi/kenari/k1 with r and returns
// the lanes the ledger holds runs on and the run's stderr.
func runRefusedCase(t *testing.T, first string, r quota.Reader) ([]string, string) {
	t.Helper()
	testenv.TempDir(t)
	var stderr bytes.Buffer
	h, m, _ := strings.Cut(first, "/")
	a, f, repo := quotaRepo(t, rosterLane(h, m)+rosterLane("pi", "kenari/k1"), r, &stderr)
	f.onRun = workerCommitsAndReports(t, a, repo)
	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Refused", Prompt: "work"})
	if err != nil {
		t.Fatalf("Run: %v (stderr %q)", err, stderr.String())
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	var lanes []string
	for _, run := range runs {
		lanes = append(lanes, run.Harness+"/"+run.Model)
	}
	return lanes, stderr.String()
}

// assertSkipped checks that first was skipped with one line naming it and
// status, and that the run launched pi/kenari/k1 instead.
func assertSkipped(t *testing.T, first, status string, lanes []string, stderr string) {
	t.Helper()
	if len(lanes) != 1 || lanes[0] != "pi/kenari/k1" {
		t.Fatalf("launched %q, want one run on pi/kenari/k1", lanes)
	}
	if want := "skipped lane: " + first + ": not logged in (HTTP " + status + ")\n"; strings.Count(stderr, want) != 1 {
		t.Errorf("stderr = %q, want %q once", stderr, want)
	}
	if strings.Contains(stderr, "launching anyway") {
		t.Errorf("stderr = %q, want no warn-and-take", stderr)
	}
}

// assertTaken checks that first was launched with today's warning.
func assertTaken(t *testing.T, first, status string, lanes []string, stderr string) {
	t.Helper()
	if len(lanes) != 1 || lanes[0] != first {
		t.Fatalf("launched %q, want one run on %s", lanes, first)
	}
	if want := "warning: " + first + ": quota unreadable, launching anyway: "; !strings.Contains(stderr, want) || !strings.Contains(stderr, "HTTP "+status) {
		t.Errorf("stderr = %q, want %q naming HTTP %s", stderr, want, status)
	}
}

// TestRunOwnLogin401Skipped: an HTTP 401 to the codex lane's own login skips
// the lane, and the next roster lane is launched (D-2147 b1).
func TestRunOwnLogin401Skipped(t *testing.T) {
	lanes, stderr := runRefusedCase(t, "codex/gpt-x", refusedReader(t, 401, quota.Settings{}, ownOpenAI(t), ""))
	assertSkipped(t, "codex/gpt-x", "401", lanes, stderr)
}

// TestRunOwnLogin403Skipped: an HTTP 403 to the lane's own login skips it too.
func TestRunOwnLogin403Skipped(t *testing.T) {
	lanes, stderr := runRefusedCase(t, "codex/gpt-x", refusedReader(t, 403, quota.Settings{}, ownOpenAI(t), ""))
	assertSkipped(t, "codex/gpt-x", "403", lanes, stderr)
}

// TestRunBorrowedLogin401Taken: pi's openai lane reads with the codex login
// (try_first); its 401 says nothing of pi's own login, so the lane is taken
// with today's warning (D-395 a).
func TestRunBorrowedLogin401Taken(t *testing.T) {
	pi := loginFile(t)
	pi.TryFirst = "codex"
	sources := quota.Builtins{"openai": {"pi": pi, "codex": loginFile(t)}}
	lanes, stderr := runRefusedCase(t, "pi/openai/gpt-x", refusedReader(t, 401, quota.Settings{}, sources, ""))
	assertTaken(t, "pi/openai/gpt-x", "401", lanes, stderr)
}

// TestRunTableLogin401Taken: a 401 to a login a quota.toml table names keeps
// today's warn-and-take, though the built-in source is the lane's own.
func TestRunTableLogin401Taken(t *testing.T) {
	s := quota.Settings{Credentials: map[string]map[string]quota.CredentialSource{"openai": {"codex": loginFile(t)}}}
	lanes, stderr := runRefusedCase(t, "codex/gpt-x", refusedReader(t, 401, s, ownOpenAI(t), ""))
	assertTaken(t, "codex/gpt-x", "401", lanes, stderr)
}

// TestRunOwnLogin5xxTaken: a server error to the lane's own login is no
// refused login: the lane is taken with today's warning.
func TestRunOwnLogin5xxTaken(t *testing.T) {
	lanes, stderr := runRefusedCase(t, "codex/gpt-x", refusedReader(t, 503, quota.Settings{}, ownOpenAI(t), ""))
	assertTaken(t, "codex/gpt-x", "503", lanes, stderr)
}

// TestRunCodexRolloutOwnLogin401Skipped: a 401 to the codex lane's own login
// skips the lane at launch though the Codex rollout answers, and the machine
// lines of the same reader still show the rollout reading.
func TestRunCodexRolloutOwnLogin401Skipped(t *testing.T) {
	sessions := t.TempDir()
	dir := filepath.Join(sessions, "2026", "11", "22")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	rollout := `{"timestamp":"2026-11-22T03:00:00Z","payload":{"rate_limits":{"primary":{"used_percent":40,"window_minutes":300,"resets_at":1796083200}}}}`
	if err := os.WriteFile(filepath.Join(dir, "rollout-1.jsonl"), []byte(rollout+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := refusedReader(t, 401, quota.Settings{}, ownOpenAI(t), sessions)
	lanes, stderr := runRefusedCase(t, "codex/gpt-x", r)
	assertSkipped(t, "codex/gpt-x", "401", lanes, stderr)
	var sources []string
	for _, l := range r.Machine(context.Background()) {
		if l.Lane == "openai" {
			sources = append(sources, l.Account+" "+l.Source)
		}
	}
	if len(sources) != 1 || sources[0] != "codex rollout" {
		t.Errorf("machine openai rows = %q, want the codex rollout reading", sources)
	}
}
