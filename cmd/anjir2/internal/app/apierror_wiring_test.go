package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ctxmeter"
)

// TestFlowDepsAPIErrorSourceForClaudeAndPi: flowDeps sets the API error reader;
// a claude writer's newest error record comes through, and so does a pi writer's.
func TestFlowDepsAPIErrorSourceForClaudeAndPi(t *testing.T) {
	l, _, wt, home, env := locEnv(t)
	locSession(t, env, wt, locT0)
	slug := ctxmeter.EncodeCwd(wt)
	line := `{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":503,"uuid":"e1","timestamp":"2026-11-13T09:00:00Z"}` + "\n"
	f, err := os.OpenFile(filepath.Join(env, "projects", slug, "s.jsonl"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(line); err != nil {
		t.Fatal(err)
	}
	f.Close()

	a := New(Opts{HarnessOverrides: filepath.Join(t.TempDir(), "none.toml")})
	d, err := a.flowDeps(l, t.TempDir(), config.Project{}, nil)
	if err != nil {
		t.Fatalf("flowDeps: %v", err)
	}
	if d.APIError == nil {
		t.Fatal("flowDeps: APIError is nil")
	}
	if d.ReviewerAPIError == nil {
		t.Fatal("flowDeps: ReviewerAPIError is nil")
	}
	rec, ok, err := d.APIError("claude", wt)
	if err != nil || !ok || rec.ID != "e1" || rec.Status != 503 || rec.Transient != nil {
		t.Fatalf("claude: %+v, %v, %v", rec, ok, err)
	}
	piDir := filepath.Join(home, ".pi", "agent", "sessions", "--"+strings.ReplaceAll(strings.TrimPrefix(wt, "/"), "/", "-")+"--")
	if err := os.MkdirAll(piDir, 0o755); err != nil {
		t.Fatal(err)
	}
	piLine := `{"type":"message","id":"p1","timestamp":"2026-11-13T09:00:00Z","message":{"role":"assistant","stopReason":"error","responseId":"p1","errorMessage":"503: {\"code\":\"all_providers_failed\",\"message\":\"upstream unavailable\"}"}}` + "\n"
	if err := os.WriteFile(filepath.Join(piDir, "s.jsonl"), []byte(piLine), 0o644); err != nil {
		t.Fatal(err)
	}
	rec, ok, err = d.APIError("pi", wt)
	if err != nil || !ok || rec.ID != "p1" || rec.Status != 503 || rec.Code != "all_providers_failed" || rec.Transient == nil || !*rec.Transient {
		t.Fatalf("pi: %+v, %v, %v", rec, ok, err)
	}
}
