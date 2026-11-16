package gitx

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// globKinds decides file kinds from the project's own glob rules.
type globKinds struct {
	source []string
	tests  []string
}

func (k globKinds) IsSource(p string) bool { return config.PathsMatch(k.source, []string{p}) }
func (k globKinds) IsTest(p string) bool   { return config.PathsMatch(k.tests, []string{p}) }

// pythonKinds is a Python layout: .py files are source, test_*.py are tests.
var pythonKinds = globKinds{source: []string{"**/*.py"}, tests: []string{"**/test_*.py"}}

// writeText writes rel under dir with body.
func writeText(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestPackageLinesPython: a Python package counts its source files, leaves out
// its test file and its data file, and lists the directory once.
func TestPackageLinesPython(t *testing.T) {
	r := repo(t)
	writeText(t, r, "app/a.py", "a\nb\nc\n")
	writeText(t, r, "app/test_a.py", "t1\nt2\nt3\nt4\nt5\n")
	writeText(t, r, "app/data.json", "1\n2\n3\n4\n5\n6\n7\n8\n9\n")
	commitAllIn(t, r, "base")
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	writeText(t, wt, "app/b.py", "x\ny\n")
	commitAllIn(t, wt, "add b")

	pkgs, err := PackageLineCounts(r, "main", "ticket", pythonKinds)
	if err != nil {
		t.Fatalf("PackageLineCounts: %v", err)
	}
	want := []PackageLines{{
		Dir: "app", Before: 3, After: 5,
		Files: []FileLines{
			{Path: "app/a.py", Before: 3, After: 3},
			{Path: "app/b.py", Before: 0, After: 2},
		},
	}}
	if !reflect.DeepEqual(pkgs, want) {
		t.Fatalf("PackageLineCounts = %+v, want %+v", pkgs, want)
	}
}

// TestPackageLinesTestOnlyChangeListsDir: a test-only change lists its
// directory, whose source count does not move.
func TestPackageLinesTestOnlyChangeListsDir(t *testing.T) {
	r := repo(t)
	writeText(t, r, "app/a.py", "a\nb\nc\n")
	writeText(t, r, "app/test_a.py", "t1\nt2\n")
	commitAllIn(t, r, "base")
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	writeText(t, wt, "app/test_a.py", "t1\nt2\nt3\nt4\nt5\n")
	commitAllIn(t, wt, "test only")

	pkgs, err := PackageLineCounts(r, "main", "ticket", pythonKinds)
	if err != nil {
		t.Fatalf("PackageLineCounts: %v", err)
	}
	want := []PackageLines{
		{Dir: "app", Before: 3, After: 3, Files: []FileLines{{Path: "app/a.py", Before: 3, After: 3}}},
	}
	if !reflect.DeepEqual(pkgs, want) {
		t.Fatalf("PackageLineCounts = %+v, want %+v", pkgs, want)
	}
}

// TestPackageLinesTestsDirDropped: a directory that holds only test files has
// no source count, so it is left out.
func TestPackageLinesTestsDirDropped(t *testing.T) {
	r := repo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	writeText(t, wt, "tests/test_x.py", "t1\nt2\n")
	commitAllIn(t, wt, "tests only")

	pkgs, err := PackageLineCounts(r, "main", "ticket", pythonKinds)
	if err != nil {
		t.Fatalf("PackageLineCounts: %v", err)
	}
	if len(pkgs) != 0 {
		t.Fatalf("PackageLineCounts = %+v, want none", pkgs)
	}
}

// TestPackageLinesDocsOnlyChange: a change outside the source and test globs
// gives no row.
func TestPackageLinesDocsOnlyChange(t *testing.T) {
	r := repo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	writeText(t, wt, "README.md", "hello\n")
	commitAllIn(t, wt, "docs only")

	pkgs, err := PackageLineCounts(r, "main", "ticket", pythonKinds)
	if err != nil {
		t.Fatalf("PackageLineCounts: %v", err)
	}
	if len(pkgs) != 0 {
		t.Fatalf("PackageLineCounts = %+v, want none", pkgs)
	}
}

// TestPackageLinesBinarySkipped: a source file with a NUL byte is binary and
// is not counted.
func TestPackageLinesBinarySkipped(t *testing.T) {
	r := repo(t)
	writeText(t, r, "app/a.py", "a\nb\nc\n")
	commitAllIn(t, r, "base")
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	writeText(t, wt, "app/blob.py", "x\x00y\n")
	commitAllIn(t, wt, "binary")

	pkgs, err := PackageLineCounts(r, "main", "ticket", pythonKinds)
	if err != nil {
		t.Fatalf("PackageLineCounts: %v", err)
	}
	want := []PackageLines{
		{Dir: "app", Before: 3, After: 3, Files: []FileLines{{Path: "app/a.py", Before: 3, After: 3}}},
	}
	if !reflect.DeepEqual(pkgs, want) {
		t.Fatalf("PackageLineCounts = %+v, want %+v", pkgs, want)
	}
}

// TestPackageLinesNilKinds: no file patterns is an error and gives no rows.
func TestPackageLinesNilKinds(t *testing.T) {
	r := repo(t)
	pkgs, err := PackageLineCounts(r, "main", "main", nil)
	if err == nil || err.Error() != "no file patterns" {
		t.Fatalf("PackageLineCounts error = %v, want no file patterns", err)
	}
	if len(pkgs) != 0 {
		t.Fatalf("PackageLineCounts = %+v, want none", pkgs)
	}
}
