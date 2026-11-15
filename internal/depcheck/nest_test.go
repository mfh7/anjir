package depcheck

import (
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// nestPending is one package that rule 2 would move. target is where the
// D-274 map puts it after the earlier moves; ticket is the move that does it.
type nestPending struct {
	target string
	ticket string
}

// pendingNest holds today's single-importer packages. A row is not a failure;
// the list may only shrink, and a row that no longer holds is a failure.
var pendingNest = map[string]nestPending{
	"internal/api":           {target: "cmd/anjir2/internal/api", ticket: "MV-E"},
	"internal/app":           {target: "cmd/anjir2/internal/app", ticket: "MV-E"},
	"internal/board/view":    {target: "cmd/anjir2/internal/view", ticket: "MV-E"},
	"internal/exewatch":      {target: "cmd/anjir2/internal/exewatch", ticket: "MV-E"},
	"internal/watchdog":      {target: "internal/app/internal/watchdog", ticket: "MV-A"},
	"internal/watchdog/loop": {target: "internal/app/internal/loop", ticket: "MV-A"},
	"internal/watchdog/seat": {target: "internal/app/internal/loop/internal/seat", ticket: "MV-A"},
	"internal/architect":     {target: "internal/app/internal/architect", ticket: "MV-B"},
	"internal/refresher":     {target: "internal/app/internal/refresher", ticket: "MV-B"},
	"internal/tier":          {target: "internal/app/internal/tier", ticket: "MV-B"},
	"internal/plan":          {target: "internal/flow/internal/plan", ticket: "MV-D"},
	"internal/term":          {target: "cmd/anjir2/internal/view/internal/term", ticket: "MV-D"},
}

// nestImporters maps each package directory with a non-test .go file to its
// importers; an importer inside the package's sub-tree is not counted.
func nestImporters(rootDir string) (map[string]map[string]bool, error) {
	packages := map[string]bool{}
	importsOf := map[string][]string{}

	err := filepath.Walk(rootDir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(rootDir, p)
		if err != nil {
			return err
		}
		dir := path.Dir(filepath.ToSlash(rel))
		if dir == "." {
			return nil
		}
		packages[dir] = true

		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if err != nil {
			return nil // Skip files that can't be parsed
		}
		for _, imp := range f.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)
			if !strings.HasPrefix(importPath, modulePrefix+"/") {
				continue
			}
			importsOf[dir] = append(importsOf[dir], strings.TrimPrefix(importPath, modulePrefix+"/"))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	importers := make(map[string]map[string]bool, len(packages))
	for dir := range packages {
		importers[dir] = map[string]bool{}
	}
	for dir, targets := range importsOf {
		for _, target := range targets {
			if !packages[target] {
				continue
			}
			if dir == target || strings.HasPrefix(dir, target+"/") {
				continue
			}
			importers[target][dir] = true
		}
	}
	return importers, nil
}

// nestable reports whether rule 2 applies to a directory: it sits in the
// module's internal/ or cmd/ tree and holds no internal/ element below that.
func nestable(dir string) bool {
	parts := strings.Split(dir, "/")
	switch parts[0] {
	case "internal", "cmd":
	default:
		return false
	}
	for _, part := range parts[1:] {
		if part == "internal" {
			return false
		}
	}
	return true
}

// nestFailures returns the rule 2 failures and the stale pendingNest rows.
func nestFailures(importers map[string]map[string]bool, pending map[string]nestPending) []string {
	var errs []string

	dirs := make([]string, 0, len(importers))
	for dir := range importers {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		if !nestable(dir) || len(importers[dir]) != 1 {
			continue
		}
		if _, ok := pending[dir]; ok {
			continue
		}
		imp := ""
		for one := range importers[dir] {
			imp = one
		}
		errs = append(errs, dir+": one importer "+imp+"; move it under "+imp+"/internal/ (rule 2)")
	}

	var stale []string
	for dir := range pending {
		if !nestable(dir) || len(importers[dir]) != 1 {
			stale = append(stale, dir)
		}
	}
	sort.Strings(stale)
	for _, dir := range stale {
		errs = append(errs, "pendingNest entry "+dir+" is stale; remove it")
	}
	return errs
}

// TestSingleImporterPackagesNest verifies that today's tree has no rule 2
// failure beyond the pendingNest rows.
func TestSingleImporterPackagesNest(t *testing.T) {
	root := filepath.Join("..", "..")

	importers, err := nestImporters(root)
	if err != nil {
		t.Fatalf("nest walk failed: %v", err)
	}
	for _, v := range nestFailures(importers, pendingNest) {
		t.Error(v)
	}
}

// TestNestRuleFlagsSingleImporter verifies that a package under internal/ with
// one importer is reported.
func TestNestRuleFlagsSingleImporter(t *testing.T) {
	tmpDir := t.TempDir()
	nestWrite(t, tmpDir, "internal/b/b.go", `package b

import "github.com/mfh7/anjir/v2/internal/a"

var _ = a.X
`)
	nestWrite(t, tmpDir, "internal/a/a.go", `package a

var X = 1
`)

	importers, err := nestImporters(tmpDir)
	if err != nil {
		t.Fatalf("nest walk failed: %v", err)
	}
	failures := nestFailures(importers, nil)
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d: %v", len(failures), failures)
	}
	want := "internal/a: one importer internal/b; move it under internal/b/internal/ (rule 2)"
	if failures[0] != want {
		t.Errorf("failure = %q, want %q", failures[0], want)
	}
}

// TestNestRuleIgnoresOwnSubtree verifies that an importer inside the package's
// own sub-tree does not count, so one outside importer still fails.
func TestNestRuleIgnoresOwnSubtree(t *testing.T) {
	tmpDir := t.TempDir()
	nestWrite(t, tmpDir, "internal/a/x/x.go", `package x

import "github.com/mfh7/anjir/v2/internal/a"

var _ = a.X
`)
	nestWrite(t, tmpDir, "internal/b/b.go", `package b

import "github.com/mfh7/anjir/v2/internal/a"

var _ = a.X
`)
	nestWrite(t, tmpDir, "internal/a/a.go", `package a

var X = 1
`)

	importers, err := nestImporters(tmpDir)
	if err != nil {
		t.Fatalf("nest walk failed: %v", err)
	}
	failures := nestFailures(importers, nil)
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d: %v", len(failures), failures)
	}
	if !strings.Contains(failures[0], "internal/a: one importer internal/b;") {
		t.Errorf("failure message incorrect: %s", failures[0])
	}
}

// TestNestRuleKeepsNestedWithMoreImporters verifies that rule 2 does not apply
// to a package nested under another internal/.
func TestNestRuleKeepsNestedWithMoreImporters(t *testing.T) {
	tmpDir := t.TempDir()
	nestWrite(t, tmpDir, "internal/b/b.go", `package b

import "github.com/mfh7/anjir/v2/internal/b/internal/a"

var _ = a.X
`)
	nestWrite(t, tmpDir, "internal/b/c/c.go", `package c

import "github.com/mfh7/anjir/v2/internal/b/internal/a"

var _ = a.X
`)
	nestWrite(t, tmpDir, "internal/b/internal/a/a.go", `package a

var X = 1
`)

	importers, err := nestImporters(tmpDir)
	if err != nil {
		t.Fatalf("nest walk failed: %v", err)
	}
	failures := nestFailures(importers, nil)
	if len(failures) != 0 {
		t.Errorf("expected no failures, got: %v", failures)
	}
}

// TestNestRuleExemptsTestOnlyPackages verifies that a directory with only test
// files is neither a package nor an importer.
func TestNestRuleExemptsTestOnlyPackages(t *testing.T) {
	tmpDir := t.TempDir()
	nestWrite(t, tmpDir, "internal/a/a_test.go", `package a

import "testing"

func TestX(t *testing.T) {}
`)
	nestWrite(t, tmpDir, "internal/b/b.go", `package b

import "github.com/mfh7/anjir/v2/internal/a"
`)

	importers, err := nestImporters(tmpDir)
	if err != nil {
		t.Fatalf("nest walk failed: %v", err)
	}
	if _, ok := importers["internal/a"]; ok {
		t.Errorf("test-only directory internal/a counted as a package")
	}
	if failures := nestFailures(importers, nil); len(failures) != 0 {
		t.Errorf("expected no failures, got: %v", failures)
	}
}

// TestPendingNestStaleEntryFails verifies that a pending row whose package now
// has two importers is reported.
func TestPendingNestStaleEntryFails(t *testing.T) {
	tmpDir := t.TempDir()
	nestWrite(t, tmpDir, "internal/b/b.go", `package b

import "github.com/mfh7/anjir/v2/internal/a"

var _ = a.X
`)
	nestWrite(t, tmpDir, "internal/c/c.go", `package c

import "github.com/mfh7/anjir/v2/internal/a"

var _ = a.X
`)
	nestWrite(t, tmpDir, "internal/a/a.go", `package a

var X = 1
`)

	importers, err := nestImporters(tmpDir)
	if err != nil {
		t.Fatalf("nest walk failed: %v", err)
	}
	pending := map[string]nestPending{
		"internal/a": {target: "internal/b/internal/a", ticket: "MV-X"},
	}
	failures := nestFailures(importers, pending)
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d: %v", len(failures), failures)
	}
	want := "pendingNest entry internal/a is stale; remove it"
	if failures[0] != want {
		t.Errorf("failure = %q, want %q", failures[0], want)
	}
}

// TestPackageKeyLongestParent verifies that packageKey takes the nearest keyed
// ancestor and reports an unkeyed directory as unknown.
func TestPackageKeyLongestParent(t *testing.T) {
	cases := []struct {
		dir  string
		want string
	}{
		{"internal/app/internal/handseat", "internal/app"},
		{"internal/board/view/x", "internal/board/view"},
		{"internal/zzz", ""},
		{"cmd/anjir2/internal/view", "cmd/anjir2"},
	}
	for _, c := range cases {
		if got := packageKey(c.dir); got != c.want {
			t.Errorf("packageKey(%q) = %q, want %q", c.dir, got, c.want)
		}
	}
}

// nestWrite writes one file of a fixture tree, creating its directories.
func nestWrite(t *testing.T, rootDir, rel, content string) {
	t.Helper()
	p := filepath.Join(rootDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}
