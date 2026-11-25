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

// TestPackageLinesBlockAtLimit: a custom limit moves the mark, the header and
// the grown-file part to that limit.
func TestPackageLinesBlockAtLimit(t *testing.T) {
	pkgs := []gitx.PackageLines{
		{Dir: "internal/big", Before: 280, After: 300},
		{Dir: "internal/small", Before: 190, After: 200,
			Files: []gitx.FileLines{
				{Path: "internal/small/grown.go", Before: 240, After: 260},
				{Path: "internal/small/shrunk.go", Before: 260, After: 250},
			}},
	}
	block := PackageLinesBlockAt(pkgs, 250)
	for _, want := range []string{
		"Package lines (source files per directory, tests excluded, before -> after; * = over ~250, ask whether it holds more than one job):\n",
		"  internal/big 280 -> 300 *\n",
		"  internal/small 190 -> 200\n",
		"Files over ~250 that grew:\n  internal/small/grown.go 240 -> 260\n",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("block lacks %q:\n%s", want, block)
		}
	}
	if strings.Contains(block, "shrunk.go") {
		t.Errorf("block lists the shrunk file:\n%s", block)
	}
}

// TestPackageLinesBlockAtOff: limit 0 draws the rows only, with no mark, no
// header hint and no grown-file part.
func TestPackageLinesBlockAtOff(t *testing.T) {
	pkgs := []gitx.PackageLines{{
		Dir: "internal/big", Before: 500, After: 900,
		Files: []gitx.FileLines{{Path: "internal/big/grown.go", Before: 600, After: 800}},
	}}
	block := PackageLinesBlockAt(pkgs, 0)
	want := "Package lines (source files per directory, tests excluded, before -> after):\n  internal/big 500 -> 900\n"
	if block != want {
		t.Errorf("block = %q, want %q", block, want)
	}
	if strings.Contains(block, " *") || strings.Contains(block, "Files over") {
		t.Errorf("block marks or lists grown files with the limit off:\n%s", block)
	}
	if got := PackageLinesBlockAt(nil, 0); got != "" {
		t.Errorf("PackageLinesBlockAt(nil, 0) = %q, want empty", got)
	}
}

// TestPackageLinesBlockDefaultUnchanged: PackageLinesBlock is the block at the
// default signal, and its text still names ~400.
func TestPackageLinesBlockDefaultUnchanged(t *testing.T) {
	pkgs := []gitx.PackageLines{{
		Dir: "internal/app", Before: 390, After: 410,
		Files: []gitx.FileLines{{Path: "internal/app/a.go", Before: 390, After: 410}},
	}}
	got, want := PackageLinesBlock(pkgs), PackageLinesBlockAt(pkgs, 400)
	if got != want {
		t.Errorf("PackageLinesBlock = %q, want %q", got, want)
	}
	if !strings.Contains(got, "* = over ~400, ask whether it holds more than one job") {
		t.Errorf("default block lacks the ~400 header: %q", got)
	}
	if !strings.Contains(got, "Files over ~400 that grew:") {
		t.Errorf("default block lacks the ~400 grown part: %q", got)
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
