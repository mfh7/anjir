package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestWriterSessionSources: the flow gets the sources of one session. They read a
// home no default search reaches and a harness of the kind pi, and a reviewer's
// blocked session is not taken for a writer's session that is missing.
func TestWriterSessionSources(t *testing.T) {
	const cwd = "/work/fixmove"
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	own := filepath.Join(home, "profiles", "writer")
	repo := t.TempDir()
	d, err := New(Opts{HarnessOverrides: piBOverrides(t)}).flowDeps(mustLedger(t, repo), repo, config.Project{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ harness, dir, prefix, block string }{
		{"claude", filepath.Join(own, "projects", "-work-fixmove"), "", `{"type":"assistant","uuid":"u1","isApiErrorMessage":true,"apiErrorStatus":429}`},
		{"pi-b", filepath.Join(home, ".pi", "agent", "sessions", "--work-fixmove--"), "2026-12-28T09-00-00-000Z_", `{"type":"message","id":"m1","message":{"role":"assistant","stopReason":"error","errorMessage":"429: {\"code\":\"usage_limit_reached\"}"}}`},
	} {
		t.Run(tc.harness, func(t *testing.T) {
			if err := os.MkdirAll(tc.dir, 0o700); err != nil {
				t.Fatal(err)
			}
			for i, session := range []string{"reviewer", "writer"} {
				if err := os.WriteFile(filepath.Join(tc.dir, tc.prefix+session+".jsonl"), []byte(tc.block+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				want := i == 1
				rec, blocked, err := d.SessionAPIError(own, tc.harness, cwd, "writer")
				if err != nil || blocked != want || blocked && rec.Status != 429 {
					t.Errorf("after %s: error = %+v, %v, %v; want blocked %v", session, rec, blocked, err, want)
				}
				at, ok, err := d.SessionActivity(own, tc.harness, cwd, "writer")
				if err != nil || ok != want || ok == at.IsZero() {
					t.Errorf("after %s: activity = %v, %v, %v; want a file %v", session, at, ok, err, want)
				}
			}
		})
	}
}
