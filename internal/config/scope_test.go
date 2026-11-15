package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// scopeRepo writes a project.toml with the given extra text into a temp repo.
func scopeRepo(t *testing.T, extra string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "test_cmd = \"go test ./...\"\n" + extra
	if err := os.WriteFile(filepath.Join(dir, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestLoadScopeRequire reads a [[scope.require]] entry and cleans its paths.
func TestLoadScopeRequire(t *testing.T) {
	for name, entry := range map[string]struct{ newUnder, needs string }{
		"canonical": {"internal/", "internal/depcheck"},
		"dot":       {"./internal/", "./internal/depcheck"},
		"double":    {"internal//", "internal//depcheck"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := scopeRepo(t, "\n[[scope.require]]\nnew_under = \""+entry.newUnder+"\"\nneeds = \""+entry.needs+"\"\n")
			p, err := config.Load(dir)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if len(p.Scope.Require) != 1 {
				t.Fatalf("got %d entries, want 1", len(p.Scope.Require))
			}
			got := p.Scope.Require[0]
			if got.NewUnder != "internal" || got.Needs != "internal/depcheck" {
				t.Errorf("entry = %+v, want internal and internal/depcheck", got)
			}
		})
	}
}

// TestLoadScopeRequireRejectsBadEntry refuses an empty field, an absolute path,
// a ".." path and an unknown key in a [[scope.require]] entry.
func TestLoadScopeRequireRejectsBadEntry(t *testing.T) {
	cases := map[string]string{
		"empty new_under": `
[[scope.require]]
new_under = ""
needs     = "internal/depcheck"
`,
		"empty needs": `
[[scope.require]]
new_under = "internal/"
needs     = ""
`,
		"absolute new_under": `
[[scope.require]]
new_under = "/internal/"
needs     = "internal/depcheck"
`,
		"absolute needs": `
[[scope.require]]
new_under = "internal/"
needs     = "/internal/depcheck"
`,
		"dotdot new_under": `
[[scope.require]]
new_under = "internal/../x/"
needs     = "internal/depcheck"
`,
		"dotdot needs": `
[[scope.require]]
new_under = "internal/"
needs     = "../internal/depcheck"
`,
		"unknown key": `
[[scope.require]]
new_undr = "internal/"
needs    = "internal/depcheck"
`,
		"whole repository": `
[[scope.require]]
new_under = "./"
needs     = "internal/depcheck"
`,
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			dir := scopeRepo(t, extra)
			_, err := config.Load(dir)
			if err == nil {
				t.Fatal("Load accepted a bad [[scope.require]] entry")
			}
			if !strings.Contains(err.Error(), "scope.require") {
				t.Errorf("error %q does not name scope.require", err)
			}
		})
	}
}
