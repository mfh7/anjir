package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// reviewerHomeLedger is an open ledger in a temp directory.
func reviewerHomeLedger(t *testing.T) *ledger.Ledger {
	t.Helper()
	l, err := ledger.Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// settingsRepo is a repository with a config file, so App.Set writes a ledger
// beside it. The project.toml is empty: the built-in seats are enough here.
func settingsRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte("test_cmd = \"true\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

// readSetting opens the repository's ledger, reads key and closes the ledger.
func readSetting(t *testing.T, repo, key string) (string, bool) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	got, ok, err := l.Setting(key)
	if err != nil {
		t.Fatalf("Setting %s: %v", key, err)
	}
	return got, ok
}

// TestReviewerClaudeHomeSetting: the home comes from seat.<seat>.claude-home
// and from nowhere else. A writer's home is never a reviewer's.
func TestReviewerClaudeHomeSetting(t *testing.T) {
	l := reviewerHomeLedger(t)
	cases := []struct {
		name   string
		writer string
		review string
		want   string
	}{
		{name: "unset"},
		{name: "reviewer set", review: "/profiles/doc-reviewer", want: "/profiles/doc-reviewer"},
		{name: "writer only", writer: "/profiles/code-writer"},
		{name: "both", writer: "/profiles/code-writer", review: "/profiles/doc-reviewer", want: "/profiles/doc-reviewer"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for k := range map[string]bool{"seat.code-writer.claude-home": true, "seat.doc-reviewer.claude-home": true} {
				if err := l.SetSetting(k, ""); err != nil {
					t.Fatal(err)
				}
			}
			if c.writer != "" {
				if err := l.SetSetting("seat.code-writer.claude-home", c.writer); err != nil {
					t.Fatal(err)
				}
			}
			if c.review != "" {
				if err := l.SetSetting("seat.doc-reviewer.claude-home", c.review); err != nil {
					t.Fatal(err)
				}
			}
			got, err := reviewerClaudeHome(l, "doc-reviewer")
			if err != nil {
				t.Fatalf("reviewerClaudeHome: %v", err)
			}
			if got != c.want {
				t.Fatalf("home = %q, want %q (no fallback to the writer's home)", got, c.want)
			}
		})
	}
}

// TestFlowDepsReviewerClaudeHome: flowDeps wires the reviewer home and the
// seat-aware provider-error read, and the home is read at call time, so a value
// set after the wiring reaches the next launch.
func TestFlowDepsReviewerClaudeHome(t *testing.T) {
	isolateHome(t)
	l, _, _, _, _ := locEnv(t)
	a := New(Opts{HarnessOverrides: filepath.Join(t.TempDir(), "none.toml")})
	d, err := a.flowDeps(l, t.TempDir(), config.Project{}, nil)
	if err != nil {
		t.Fatalf("flowDeps: %v", err)
	}
	if d.ReviewerClaudeHome == nil {
		t.Fatal("flowDeps: ReviewerClaudeHome is nil")
	}
	if d.ReviewerAPIErrorIn == nil {
		t.Fatal("flowDeps: ReviewerAPIErrorIn is nil")
	}
	home, err := d.ReviewerClaudeHome("doc-reviewer")
	if err != nil || home != "" {
		t.Fatalf("unset home = %q, %v; want empty", home, err)
	}
	if err := l.SetSetting("seat.doc-reviewer.claude-home", "/profiles/set-after-wiring"); err != nil {
		t.Fatal(err)
	}
	home, err = d.ReviewerClaudeHome("doc-reviewer")
	if err != nil || home != "/profiles/set-after-wiring" {
		t.Fatalf("home after the wiring = %q, %v; want the new value", home, err)
	}
	if _, _, err := d.ReviewerAPIErrorIn("/profiles/set-after-wiring", "claude", t.TempDir(), time.Now()); err != nil {
		t.Fatalf("ReviewerAPIErrorIn: %v", err)
	}
}

// TestSetReviewerClaudeHome: the setter takes a claude-home for a seat that
// writes or reviews, stores it, and refuses it for any other seat.
func TestSetReviewerClaudeHome(t *testing.T) {
	isolateHome(t)
	repo := settingsRepo(t)
	a := New(Opts{})
	for _, c := range []struct{ key, value string }{
		{"seat.doc-reviewer.claude-home", filepath.Join(repo, "doc-reviewer-home")},
		{"seat.code-reviewer.claude-home", filepath.Join(repo, "code-reviewer-home")},
	} {
		if err := a.Set(repo, c.key, c.value); err != nil {
			t.Fatalf("Set %s: %v", c.key, err)
		}
		if got, ok := readSetting(t, repo, c.key); !ok || got != c.value {
			t.Fatalf("%s = %q, %v; want the stored path", c.key, got, ok)
		}
	}
	err := a.Set(repo, "seat.architect.claude-home", filepath.Join(repo, "architect-home"))
	if err == nil {
		t.Fatal("Set seat.architect.claude-home: no error")
	}
	if !strings.Contains(err.Error(), "only a seat that writes or reviews") {
		t.Fatalf("error = %v, want the writes-or-reviews refusal", err)
	}
	if got, ok := readSetting(t, repo, "seat.architect.claude-home"); ok {
		t.Fatalf("seat.architect.claude-home = %q; want nothing stored", got)
	}
}
