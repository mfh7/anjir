package report

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/gitx"
)

// TestPackageLinesBlockMarksOver400: 401 lines gets the mark, 400 does not,
// and a new or removed package is spelled out.
func TestPackageLinesBlockMarksOver400(t *testing.T) {
	pkgs := []gitx.PackageLines{
		{Dir: "internal/big", Before: 390, After: 401},
		{Dir: "internal/edge", Before: 400, After: 400},
		{Dir: "internal/new", Before: 0, After: 362},
		{Dir: "internal/old", Before: 120, After: 0},
	}
	block := PackageLinesBlock(pkgs)
	for _, want := range []string{
		"Package lines (source files per directory, tests excluded, before -> after; * = over ~400, ask whether it holds more than one job):\n",
		"  internal/big 390 -> 401 *\n",
		"  internal/edge 400 -> 400\n",
		"  internal/new new -> 362\n",
		"  internal/old 120 -> removed\n",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("block lacks %q:\n%s", want, block)
		}
	}
	if strings.Contains(block, "Files over ~400 that grew:") {
		t.Errorf("block has a grown-files part with no grown file:\n%s", block)
	}
	if got := PackageLinesBlock(nil); got != "" {
		t.Errorf("PackageLinesBlock(nil) = %q, want empty", got)
	}
}

// TestPackageLinesBlockGrownFilesOver400: only a file that grew past the
// signal is listed; a shrunk file and a small grown file are left out.
func TestPackageLinesBlockGrownFilesOver400(t *testing.T) {
	pkgs := []gitx.PackageLines{{
		Dir: "internal/a", Before: 910, After: 1020,
		Files: []gitx.FileLines{
			{Path: "internal/a/grown.go", Before: 390, After: 410},
			{Path: "internal/a/shrunk.go", Before: 420, After: 410},
			{Path: "internal/a/small.go", Before: 100, After: 200},
		},
	}}
	block := PackageLinesBlock(pkgs)
	if !strings.Contains(block, "Files over ~400 that grew:\n  internal/a/grown.go 390 -> 410\n") {
		t.Errorf("block lacks the grown file:\n%s", block)
	}
	for _, unwanted := range []string{"shrunk.go", "small.go"} {
		if strings.Contains(block, unwanted) {
			t.Errorf("block lists %q:\n%s", unwanted, block)
		}
	}

	quiet := PackageLinesBlock([]gitx.PackageLines{{
		Dir: "internal/a", Before: 100, After: 200,
		Files: []gitx.FileLines{{Path: "internal/a/small.go", Before: 100, After: 200}},
	}})
	if strings.Contains(quiet, "Files over ~400 that grew:") {
		t.Errorf("block has a grown-files part with nothing qualifying:\n%s", quiet)
	}
}

// TestPackageLinesBlockCap: 35 packages give 30 rows and one "... and 5 more".
func TestPackageLinesBlockCap(t *testing.T) {
	var pkgs []gitx.PackageLines
	for i := range 35 {
		pkgs = append(pkgs, gitx.PackageLines{Dir: fmt.Sprintf("p/%02d", i), Before: 1, After: 2})
	}
	block := PackageLinesBlock(pkgs)
	rows := 0
	for line := range strings.SplitSeq(block, "\n") {
		if strings.HasPrefix(line, "  p/") {
			rows++
		}
	}
	if rows != 30 {
		t.Errorf("rows = %d, want 30:\n%s", rows, block)
	}
	if !strings.Contains(block, "  ... and 5 more\n") {
		t.Errorf("block lacks the cap line:\n%s", block)
	}
}
