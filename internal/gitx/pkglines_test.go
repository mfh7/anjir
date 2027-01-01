package gitx

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// goKinds is the Go layout: .go files are source, _test.go files are tests.
var goKinds = globKinds{source: []string{"**/*.go"}, tests: []string{"**/*_test.go"}}

// writeLines writes rel under dir with n lines, the first a package clause.
func writeLines(t *testing.T, dir, rel string, n int) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "package p\n" + strings.Repeat("// line\n", n-1)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// commitAllIn stages and commits everything in dir.
func commitAllIn(t *testing.T, dir, message string) {
	t.Helper()
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-m", message)
}

// TestPackageLinesCountsNonTestGo: a package of 3 non-test lines grows by a
// 2-line file, and the test file is not counted.
func TestPackageLinesCountsNonTestGo(t *testing.T) {
	r := repo(t)
	writeLines(t, r, "pkg/a.go", 3)
	writeLines(t, r, "pkg/a_test.go", 5)
	commitAllIn(t, r, "a")
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	writeLines(t, wt, "pkg/b.go", 2)
	commitAllIn(t, wt, "b")

	pkgs, err := PackageLineCounts(r, "main", "ticket", goKinds)
	if err != nil {
		t.Fatalf("PackageLineCounts: %v", err)
	}
	want := []PackageLines{{
		Dir: "pkg", Before: 3, After: 5,
		Files: []FileLines{
			{Path: "pkg/a.go", Before: 3, After: 3},
			{Path: "pkg/b.go", Before: 0, After: 2},
		},
	}}
	if !reflect.DeepEqual(pkgs, want) {
		t.Fatalf("PackageLineCounts = %+v, want %+v", pkgs, want)
	}
}

// TestPackageLinesNewAndRemovedPackage: a new directory counts 0 before, and a
// directory whose files are all deleted counts 0 after.
func TestPackageLinesNewAndRemovedPackage(t *testing.T) {
	r := repo(t)
	writeLines(t, r, "old/a.go", 4)
	commitAllIn(t, r, "old")
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	writeLines(t, wt, "fresh/a.go", 2)
	git(t, wt, "rm", "old/a.go")
	commitAllIn(t, wt, "move")

	pkgs, err := PackageLineCounts(r, "main", "ticket", goKinds)
	if err != nil {
		t.Fatalf("PackageLineCounts: %v", err)
	}
	want := []PackageLines{
		{Dir: "fresh", Before: 0, After: 2, Files: []FileLines{{Path: "fresh/a.go", Before: 0, After: 2}}},
		{Dir: "old", Before: 4, After: 0, Files: []FileLines{{Path: "old/a.go", Before: 4, After: 0}}},
	}
	if !reflect.DeepEqual(pkgs, want) {
		t.Fatalf("PackageLineCounts = %+v, want %+v", pkgs, want)
	}
}

// TestPackageLinesDirectFilesOnly: a subdirectory is its own package, so a
// change in p/sub lists p/sub only and p's count leaves out p/sub's file.
func TestPackageLinesDirectFilesOnly(t *testing.T) {
	r := repo(t)
	writeLines(t, r, "p/x.go", 2)
	writeLines(t, r, "p/sub/y.go", 2)
	commitAllIn(t, r, "base")
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	writeLines(t, wt, "p/x.go", 4)
	writeLines(t, wt, "p/sub/y.go", 3)
	commitAllIn(t, wt, "grow")

	pkgs, err := PackageLineCounts(r, "main", "ticket", goKinds)
	if err != nil {
		t.Fatalf("PackageLineCounts: %v", err)
	}
	want := []PackageLines{
		{Dir: "p", Before: 2, After: 4, Files: []FileLines{{Path: "p/x.go", Before: 2, After: 4}}},
		{Dir: "p/sub", Before: 2, After: 3, Files: []FileLines{{Path: "p/sub/y.go", Before: 2, After: 3}}},
	}
	if !reflect.DeepEqual(pkgs, want) {
		t.Fatalf("PackageLineCounts = %+v, want %+v", pkgs, want)
	}
}

// TestPackageLinesTestOnlyChange: a change to a test file lists its package,
// whose non-test count does not move.
func TestPackageLinesTestOnlyChange(t *testing.T) {
	r := repo(t)
	writeLines(t, r, "p/a.go", 3)
	writeLines(t, r, "p/a_test.go", 2)
	commitAllIn(t, r, "base")
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	writeLines(t, wt, "p/a_test.go", 5)
	commitAllIn(t, wt, "test only")

	pkgs, err := PackageLineCounts(r, "main", "ticket", goKinds)
	if err != nil {
		t.Fatalf("PackageLineCounts: %v", err)
	}
	want := []PackageLines{
		{Dir: "p", Before: 3, After: 3, Files: []FileLines{{Path: "p/a.go", Before: 3, After: 3}}},
	}
	if !reflect.DeepEqual(pkgs, want) {
		t.Fatalf("PackageLineCounts = %+v, want %+v", pkgs, want)
	}
}

// TestPackageLinesNoGoChange: a change without a .go file gives no package.
func TestPackageLinesNoGoChange(t *testing.T) {
	r := repo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "notes.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	commitAllIn(t, wt, "docs only")

	pkgs, err := PackageLineCounts(r, "main", "ticket", goKinds)
	if err != nil {
		t.Fatalf("PackageLineCounts: %v", err)
	}
	if len(pkgs) != 0 {
		t.Fatalf("PackageLineCounts = %+v, want none", pkgs)
	}
}

// TestPackageLinesUnusualPaths: git quotes non-ASCII, tab and quote names by
// default; the counts must still land on the right package and file.
func TestPackageLinesUnusualPaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not allow a tab or a quote in a file name")
	}
	r := repo(t)
	writeLines(t, r, "cafe-with-accent/a.go", 3)
	writeLines(t, r, "pkg/é.go", 2)
	writeLines(t, r, "pkg/tab\tname.go", 1)
	writeLines(t, r, "pkg/quote\"name.go", 1)
	commitAllIn(t, r, "base")
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	writeLines(t, wt, "cafe-with-accent/a.go", 5)
	writeLines(t, wt, "pkg/é.go", 4)
	writeLines(t, wt, "pkg/tab\tname.go", 3)
	writeLines(t, wt, "pkg/quote\"name.go", 2)
	commitAllIn(t, wt, "grow")

	pkgs, err := PackageLineCounts(r, "main", "ticket", goKinds)
	if err != nil {
		t.Fatalf("PackageLineCounts: %v", err)
	}
	want := []PackageLines{
		{Dir: "cafe-with-accent", Before: 3, After: 5, Files: []FileLines{{Path: "cafe-with-accent/a.go", Before: 3, After: 5}}},
		{Dir: "pkg", Before: 4, After: 9, Files: []FileLines{
			{Path: "pkg/quote\"name.go", Before: 1, After: 2},
			{Path: "pkg/tab\tname.go", Before: 1, After: 3},
			{Path: "pkg/é.go", Before: 2, After: 4},
		}},
	}
	if !reflect.DeepEqual(pkgs, want) {
		t.Fatalf("PackageLineCounts = %+v, want %+v", pkgs, want)
	}
}
