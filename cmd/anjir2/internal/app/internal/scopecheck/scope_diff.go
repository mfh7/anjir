package scopecheck

import (
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
)

// hunkHeader reads the old start and the two line counts of a unified diff
// hunk header.
var hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// diffEdit is one changed old line of a hunk: a removed old line, or an
// insertion after old line line (line 0 means before the first line).
type diffEdit struct {
	line int
	ins  bool
}

// diffIdentifiers returns the Go declarations whose signature or spec the
// brief's diff block changes, in diff order, each once, at most scopeMaxNames.
func diffIdentifiers(cache *goCache, brief string) []string {
	body, ok := briefcheck.DiffBlock([]byte(brief))
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	var names []string
	add := func(n string) {
		if !seen[n] && len(names) < scopeMaxNames {
			seen[n] = true
			names = append(names, n)
		}
	}
	lines := strings.Split(body, "\n")
	file := ""
	for i := 0; i < len(lines); i++ {
		if p, ok := strings.CutPrefix(lines[i], "--- "); ok {
			file = ""
			if p, ok := strings.CutPrefix(p, "a/"); ok && strings.HasSuffix(p, ".go") {
				file = p
			}
			continue
		}
		m := hunkHeader.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		n := func(s string) int {
			if s == "" {
				return 1
			}
			v, _ := strconv.Atoi(s)
			return v
		}
		old, oldLeft, newLeft := n(m[1]), n(m[2]), n(m[4])
		if oldLeft == 0 {
			old++
		}
		var src []string
		if file != "" {
			if b, err := os.ReadFile(filepath.Join(cache.repo, filepath.FromSlash(file))); err == nil {
				src = strings.Split(string(b), "\n")
			}
		}
		fits := src != nil
		var edits []diffEdit
		for i+1 < len(lines) && (oldLeft > 0 || newLeft > 0) {
			i++
			l := lines[i]
			kind, text := byte(' '), ""
			if l != "" {
				kind, text = l[0], l[1:]
			}
			switch kind {
			case '\\':
				continue
			case '+':
				newLeft--
				edits = append(edits, diffEdit{old - 1, true})
				continue
			case '-':
				edits = append(edits, diffEdit{old, false})
			default:
				newLeft--
			}
			oldLeft--
			if old < 1 || old > len(src) || src[old-1] != text {
				fits = false
			}
			old++
		}
		if !fits {
			continue
		}
		gf, err := cache.parse(file)
		if err != nil {
			continue
		}
		for _, n := range changedNames(cache.fset, gf.file, edits) {
			add(n)
		}
	}
	return names
}

// changedNames maps the edits of one file onto its declarations: a func or
// method whose signature lines change, and a type, var or const whose spec
// lines change. A change only inside a body or a doc comment yields nothing.
func changedNames(fset *token.FileSet, f *ast.File, edits []diffEdit) []string {
	var out []string
	hit := func(p, q token.Pos) bool {
		s, e := fset.Position(p).Line, fset.Position(q).Line
		for _, d := range edits {
			if s <= d.line && (d.line < e || !d.ins && d.line == e) {
				return true
			}
		}
		return false
	}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			end := d.End()
			if d.Body != nil {
				end = d.Body.Lbrace
			}
			if hit(d.Pos(), end) {
				out = append(out, d.Name.Name)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				if !hit(spec.Pos(), spec.End()) {
					continue
				}
				switch s := spec.(type) {
				case *ast.TypeSpec:
					out = append(out, s.Name.Name)
				case *ast.ValueSpec:
					for _, n := range s.Names {
						out = append(out, n.Name)
					}
				}
			}
		}
	}
	return out
}
