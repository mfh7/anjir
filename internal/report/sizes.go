package report

import (
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/gitx"
)

// DefaultPackageLineSignal is D-21's signal, not a limit: a package over it is
// a reason to ask whether it holds more than one job.
const DefaultPackageLineSignal = 400

// maxSizeRows caps the package rows; the rest becomes one "... and N more".
const maxSizeRows = 30

// PackageLinesBlock renders the package line counts of a ticket's diffstat,
// then the files over the default signal that grew; an empty list gives "".
func PackageLinesBlock(pkgs []gitx.PackageLines) string {
	return PackageLinesBlockAt(pkgs, DefaultPackageLineSignal)
}

// PackageLinesBlockAt is PackageLinesBlock at limit: a package or a file over
// limit is marked, and limit 0 (off) draws the rows with no mark and no
// grown-file part.
func PackageLinesBlockAt(pkgs []gitx.PackageLines, limit int) string {
	if len(pkgs) == 0 {
		return ""
	}
	var b strings.Builder
	if limit > 0 {
		fmt.Fprintf(&b, "Package lines (source files per directory, tests excluded, before -> after; * = over ~%d, ask whether it holds more than one job):\n", limit)
	} else {
		b.WriteString("Package lines (source files per directory, tests excluded, before -> after):\n")
	}
	shown := pkgs
	if len(shown) > maxSizeRows {
		shown = shown[:maxSizeRows]
	}
	for _, p := range shown {
		mark := ""
		if limit > 0 && p.After > limit {
			mark = " *"
		}
		fmt.Fprintf(&b, "  %s %s%s\n", p.Dir, sizePair(p.Before, p.After), mark)
	}
	if n := len(pkgs) - len(shown); n > 0 {
		fmt.Fprintf(&b, "  ... and %d more\n", n)
	}
	if limit <= 0 {
		return b.String()
	}
	grown := grownFiles(pkgs, limit)
	if len(grown) > 0 {
		fmt.Fprintf(&b, "Files over ~%d that grew:\n", limit)
		for _, f := range grown {
			fmt.Fprintf(&b, "  %s %d -> %d\n", f.Path, f.Before, f.After)
		}
	}
	return b.String()
}

// sizePair spells out a package that appeared or disappeared.
func sizePair(before, after int) string {
	switch {
	case before == 0 && after > 0:
		return fmt.Sprintf("new -> %d", after)
	case after == 0 && before > 0:
		return fmt.Sprintf("%d -> removed", before)
	}
	return fmt.Sprintf("%d -> %d", before, after)
}

// grownFiles lists the files that grew past limit, in package order.
func grownFiles(pkgs []gitx.PackageLines, limit int) []gitx.FileLines {
	var grown []gitx.FileLines
	for _, p := range pkgs {
		for _, f := range p.Files {
			if f.After > f.Before && f.After > limit {
				grown = append(grown, f)
			}
		}
	}
	return grown
}
