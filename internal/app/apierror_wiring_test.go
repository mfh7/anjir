package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestFlowDepsAPIErrorSourceForClaudeNotPi: flowDeps sets the API error reader;
// a claude writer's newest error record comes through, and pi gets no record
// (the reader refuses the harness, which the guard ignores).
func TestFlowDepsAPIErrorSourceForClaudeNotPi(t *testing.T) {
	l, _, wt, _, env := locEnv(t)
	locSession(t, env, wt, locT0)
	slug := strings.NewReplacer("/", "-", ".", "-").Replace(wt)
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
	rec, ok, err := d.APIError("claude", wt)
	if err != nil || !ok || rec.ID != "e1" || rec.Status != 503 || rec.Transient != nil {
		t.Fatalf("claude: %+v, %v, %v", rec, ok, err)
	}
	if rec, ok, err := d.APIError("pi", wt); ok || err == nil {
		t.Fatalf("pi: %+v, %v, %v; want no record and an error", rec, ok, err)
	}
}
