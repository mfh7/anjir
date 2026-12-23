package scopecheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// scopeGit runs a git command in dir and fails the test on error.
func scopeGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// scopeRepo creates a git repository with the given files committed.
func scopeRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	scopeGit(t, dir, "init", "-b", "main")
	scopeGit(t, dir, "config", "user.name", "Test")
	scopeGit(t, dir, "config", "user.email", "test@example.com")
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scopeGit(t, dir, "add", "-A")
	scopeGit(t, dir, "commit", "-m", "base")
	return dir
}

// TestScopeWarningsCallerOutside is the SHOW1 case: Summary is defined in a
// scope file and called in a test file outside the scope, so one line names
// that outside file.
func TestScopeWarningsCallerOutside(t *testing.T) {
	repo := scopeRepo(t, map[string]string{
		"internal/report/report.go":      "package report\n\n// Summary is the report summary.\nfunc Summary() string { return \"\" }\n",
		"internal/report/report_test.go": "package report\n\nfunc TestSummary(t *testing.T) { Summary() }\n",
	})
	brief := "change `report.Summary` in the report package"
	lines := Warnings(repo, brief, []string{"internal/report/report.go"}, config.Project{})
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1: %v", len(lines), lines)
	}
	want := "scope: Summary (defined in internal/report/report.go) is used outside the scope: internal/report/report_test.go"
	if lines[0] != want {
		t.Errorf("line = %q, want %q", lines[0], want)
	}
}

// TestScopeWarningsNoScope: without a scope nothing is guarded.
func TestScopeWarningsNoScope(t *testing.T) {
	repo := scopeRepo(t, map[string]string{
		"a.go": "package a\n\nfunc One() {}\n",
	})
	if lines := Warnings(repo, "change `One`", nil, config.Project{}); lines != nil {
		t.Errorf("got %v, want nil", lines)
	}
}

// TestScopeWarningsUndefinedNameIgnored: a backticked name no scope file
// defines gives no line.
func TestScopeWarningsUndefinedNameIgnored(t *testing.T) {
	repo := scopeRepo(t, map[string]string{
		"a.go": "package a\n\nfunc One() {}\n",
	})
	lines := Warnings(repo, "change `Ghost` in a.go", []string{"a.go"}, config.Project{})
	if len(lines) != 0 {
		t.Fatalf("got %v, want no lines", lines)
	}
}

// TestScopeWarningsAllInside: every use of a defined name sits inside the
// scope, so nothing is printed.
func TestScopeWarningsAllInside(t *testing.T) {
	repo := scopeRepo(t, map[string]string{
		"pkg/x.go": "package pkg\n\nfunc One() {}\n",
		"pkg/y.go": "package pkg\n\nfunc Other() { One() }\n",
	})
	lines := Warnings(repo, "change `pkg.One`", []string{"pkg"}, config.Project{})
	if len(lines) != 0 {
		t.Fatalf("got %v, want no lines", lines)
	}
}

// TestScopeWarningsMethodDefined: a method of a type in a scope file, called
// outside the scope, gives one line.
func TestScopeWarningsMethodDefined(t *testing.T) {
	repo := scopeRepo(t, map[string]string{
		"internal/deps/deps.go": "package deps\n\ntype Deps struct{}\n\nfunc (d Deps) reviewed() bool { return true }\n",
		"internal/flow/flow.go": "package flow\n\nfunc Use(d deps.Deps) bool { return d.reviewed() }\n",
	})
	lines := Warnings(repo, "change `Deps.reviewed`", []string{"internal/deps/deps.go"}, config.Project{})
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1: %v", len(lines), lines)
	}
	want := "scope: reviewed (defined in internal/deps/deps.go) is used outside the scope: internal/flow/flow.go"
	if lines[0] != want {
		t.Errorf("line = %q, want %q", lines[0], want)
	}
}

// TestScopeWarningsDirectoryScope: a directory scope entry finds the func its
// files define and names the outside file that uses it.
func TestScopeWarningsDirectoryScope(t *testing.T) {
	repo := scopeRepo(t, map[string]string{
		"internal/report/report.go":      "package report\n\nfunc Summary() string { return \"\" }\n",
		"internal/report/report_test.go": "package report\n\nfunc TestSummary(t *testing.T) { Summary() }\n",
		"internal/other/use.go":          "package other\n\nfunc Use() string { return report.Summary() }\n",
	})
	lines := Warnings(repo, "change `report.Summary`", []string{"internal/report"}, config.Project{})
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1: %v", len(lines), lines)
	}
	want := "scope: Summary (defined in internal/report/report.go) is used outside the scope: internal/other/use.go"
	if lines[0] != want {
		t.Errorf("line = %q, want %q", lines[0], want)
	}
}

// TestScopeWarningsIgnoresPlainWords: the brief's prose never fills the name
// cap, so a real identifier further down is still checked.
func TestScopeWarningsIgnoresPlainWords(t *testing.T) {
	repo := scopeRepo(t, map[string]string{
		"pkg/x.go": "package pkg\n\nfunc Name() {}\n",
		"pkg/y.go": "package pkg\n\nfunc Use() { Name() }\n",
	})
	words := make([]string, 60)
	for i := range words {
		words[i] = []string{"Feature", "ticket", "the", "run", "scope", "brief"}[i%6]
	}
	brief := strings.Join(words, " ") + " change `pkg.Name`"
	lines := Warnings(repo, brief, []string{"pkg/x.go"}, config.Project{})
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1: %v", len(lines), lines)
	}
	want := "scope: Name (defined in pkg/x.go) is used outside the scope: pkg/y.go"
	if lines[0] != want {
		t.Errorf("line = %q, want %q", lines[0], want)
	}
}

// TestScopeWarningsPython: a Python scope file declares the name and a test
// file outside the scope uses it, so the line says "declared in".
func TestScopeWarningsPython(t *testing.T) {
	repo := scopeRepo(t, map[string]string{
		"app/core.py":        "def load_user(user_id):\n    return user_id\n",
		"tests/test_core.py": "from app.core import load_user\n\nload_user(1)\n",
	})
	lines := Warnings(repo, "change `load_user`", []string{"app/core.py"}, config.Project{})
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1: %v", len(lines), lines)
	}
	want := "scope: load_user (declared in app/core.py) is used outside the scope: tests/test_core.py"
	if lines[0] != want {
		t.Errorf("line = %q, want %q", lines[0], want)
	}
}

// TestScopeWarningsGoUnchanged: a Go scope file keeps the "defined in" line.
func TestScopeWarningsGoUnchanged(t *testing.T) {
	repo := scopeRepo(t, map[string]string{
		"pkg/x.go": "package pkg\n\nfunc One() {}\n",
		"pkg/y.go": "package pkg\n\nfunc Use() { One() }\n",
	})
	lines := Warnings(repo, "change `pkg.One`", []string{"pkg/x.go"}, config.Project{})
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1: %v", len(lines), lines)
	}
	want := "scope: One (defined in pkg/x.go) is used outside the scope: pkg/y.go"
	if lines[0] != want {
		t.Errorf("line = %q, want %q", lines[0], want)
	}
}

// TestScopeWarningsNonSourceIgnored: a README that names the word is not a
// source or test file, so it gives no line.
func TestScopeWarningsNonSourceIgnored(t *testing.T) {
	repo := scopeRepo(t, map[string]string{
		"app/core.py": "def load_user(user_id):\n    return user_id\n",
		"README.md":   "Call load_user to load a user.\n",
	})
	lines := Warnings(repo, "change `load_user`", []string{"app/core.py"}, config.Project{})
	if len(lines) != 0 {
		t.Fatalf("got %v, want no lines", lines)
	}
}

// TestScopeWarningsDirEntrySkipsTests: a directory entry walks source files
// only, so a test file that holds the word gives no line.
func TestScopeWarningsDirEntrySkipsTests(t *testing.T) {
	repo := scopeRepo(t, map[string]string{
		"app/core.py":      "def load(user_id):\n    return user_id\n",
		"app/test_core.py": "def test_load():\n    load_user = 1\n    return load_user\n",
	})
	lines := Warnings(repo, "change `load_user`", []string{"app"}, config.Project{})
	if len(lines) != 0 {
		t.Fatalf("got %v, want no lines", lines)
	}
}

// TestScopeWarningsShortNameIgnored: a name of one or two letters draws no
// warning in a Go or another source file; a name of three letters still does
// (GitHub issue #55).
func TestScopeWarningsShortNameIgnored(t *testing.T) {
	repo := scopeRepo(t, map[string]string{
		"lib/a.py":  "import geo as g\nab = g.x\nabc = ab\n",
		"lib/b.py":  "for g in y:\n    ab = abc = g\n",
		"go/a.go":   "package a\n\nfunc f() {}\n\ntype A struct{}\n\nfunc Run() {}\n",
		"go/b/b.go": "package b\n\nfunc f() { var A int; Run() }\n",
	})
	got := Warnings(repo, "change `g`, `ab`, `abc`, `f`, `A` and `Run`", []string{"lib/a.py", "go/a.go"}, config.Project{})
	want := []string{
		"scope: abc (declared in lib/a.py) is used outside the scope: lib/b.py",
		"scope: Run (defined in go/a.go) is used outside the scope: go/b/b.go",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Warnings = %q, want %q", got, want)
	}
}
