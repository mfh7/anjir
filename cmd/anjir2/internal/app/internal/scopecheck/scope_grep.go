package scopecheck

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/internal/gitx"
)

// scopeMaxNames is how many identifiers of one brief the check follows; more
// than that and the brief stops to be a scope guard.
const scopeMaxNames = 40

// scopeMinName is the shortest identifier the fallback word rule follows: a
// name of one or two letters, such as a loop variable or a module alias, is in
// too many files to say anything (GitHub issue #55).
const scopeMinName = 3

// scopeMaxFiles caps the files read from one directory scope entry.
const scopeMaxFiles = 200

// isGoIdentifier reports whether s has the shape of a Go identifier.
func isGoIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		start := i == 0
		if r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			continue
		}
		if !start && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}

// briefIdentifiers picks the names a brief points at: backticked words and
// dotted qualified names (pkg.Name, Type.Method), taking the last dot element.
// A plain word outside backticks is prose, not a name. Each name appears at
// most once, in first-seen order; only names of scopeMinName letters or more
// count towards the scopeMaxNames cap, so a short name never pushes out a long
// one.
func briefIdentifiers(brief string) []string {
	seen := map[string]bool{}
	var names []string
	longCount := 0
	add := func(s string) {
		if !isGoIdentifier(s) || seen[s] {
			return
		}
		if len(s) >= scopeMinName {
			if longCount == scopeMaxNames {
				return
			}
			longCount++
		}
		seen[s] = true
		names = append(names, s)
	}
	for _, word := range strings.Fields(brief) {
		if strings.Contains(word, "`") {
			for _, part := range strings.Split(word, "`") {
				part = strings.Trim(part, ".,;:!?()[]{}\"'")
				elements := dotElems(part)
				if elements != nil {
					add(elements[len(elements)-1])
				}
			}
			continue
		}
		// A dotted word is a qualified name when its last dot sits inside the
		// word and every dot element is a Go identifier; take the last element.
		elements := dotElems(word)
		if len(elements) >= 2 {
			add(elements[len(elements)-1])
		}
	}
	return names
}

// dotElems splits s on dots; a bare word is one element. Nil means s is a
// dotted word with a dot at the edge, like "e.g.", or with a non-identifier
// element.
func dotElems(s string) []string {
	s = strings.Trim(s, ".,;:!?()[]{}\"'")
	if s == "" {
		return nil
	}
	if !strings.Contains(s, ".") {
		if isGoIdentifier(s) {
			return []string{s}
		}
		return nil
	}
	elements := strings.Split(s, ".")
	if elements[0] == "" || elements[len(elements)-1] == "" {
		return nil
	}
	for _, e := range elements {
		if !isGoIdentifier(e) {
			return nil
		}
	}
	return elements
}

// definesName reports whether the text of a scope .go file defines name: a
// plain text match on "func Name(", a method line "func (recv) Name(",
// "type Name " and "Name =" is enough for the guard's purpose.
func definesName(content, name string) bool {
	for _, line := range strings.Split(content, "\n") {
		if strings.Contains(line, "func "+name+"(") ||
			(strings.HasPrefix(line, "func (") && strings.Contains(line, ") "+name+"(")) ||
			strings.Contains(line, "type "+name+" ") ||
			strings.Contains(line, "type "+name+"{") ||
			strings.Contains(line, " "+name+" =") {
			return true
		}
	}
	return false
}

// scopeDefFiles lists the scope's source files for the "holds" side: a file
// entry as it is, and the source files of a directory entry, test files
// skipped, at most scopeMaxFiles per entry.
func scopeDefFiles(repo string, scope []string, kinds gitx.FileKinds) []string {
	var files []string
	for _, s := range scope {
		if kinds.IsSource(s) {
			files = append(files, s)
			continue
		}
		root := filepath.Join(repo, s)
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			continue
		}
		n := 0
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(repo, p)
			if err != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			if !kinds.IsSource(rel) || kinds.IsTest(rel) {
				return nil
			}
			files = append(files, rel)
			n++
			if n == scopeMaxFiles {
				return fs.SkipAll
			}
			return nil
		})
	}
	return files
}

// wordHit reports whether content holds name as a whole word, the git grep -w
// rule: the neighbours are not letters, digits or "_".
func wordHit(content, name string) bool {
	for i := 0; ; {
		j := strings.Index(content[i:], name)
		if j < 0 {
			return false
		}
		start := i + j
		end := start + len(name)
		if (start == 0 || !isWordByte(content[start-1])) && (end == len(content) || !isWordByte(content[end])) {
			return true
		}
		i = start + 1
	}
}

// isWordByte reports whether b is a word byte in the git grep -w sense.
func isWordByte(b byte) bool {
	return b == '_' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// scopeHit is the scope file that holds a name and the verb its line uses.
type scopeHit struct {
	file string
	verb string
}

// Warnings lists, one line each, the identifiers the brief names that
// the scope holds and that files outside the scope use, and the Go
// declarations the brief's diff changes that are held and used the same
// way. It never refuses the run and writes no ledger; a git error becomes
// one "grep failed" line and the check goes on.
func Warnings(repo, brief string, scope []string, kinds gitx.FileKinds) []string {
	if len(scope) == 0 {
		return nil
	}
	cache := newGoCache(repo)
	lang := newLangCache(repo)
	names := briefIdentifiers(brief)
	seen := map[string]bool{}
	for _, n := range names {
		seen[n] = true
	}
	for _, n := range diffIdentifiers(cache, brief) {
		if seen[n] {
			continue
		}
		seen[n] = true
		names = append(names, n)
	}
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	type nameInfo struct {
		hit      scopeHit
		textDef  bool
		defs     []goDef
		langDecl bool
		fams     map[string]bool
	}
	info := map[string]*nameInfo{}
	for _, n := range names {
		info[n] = &nameInfo{}
	}
	for _, s := range scopeDefFiles(repo, scope, kinds) {
		if strings.HasSuffix(s, ".go") {
			dir := path.Dir(s)
			importPath, hasMod := moduleImportPath(repo, dir)
			if hasMod {
				if gf, err := cache.parse(s); err == nil {
					defs := goDefsOf(gf.file, goDef{dir: dir, importPath: importPath, pkgName: gf.pkgName}, want)
					for n, ds := range defs {
						inf := info[n]
						inf.defs = append(inf.defs, ds...)
						if inf.hit.file == "" {
							inf.hit = scopeHit{file: s, verb: "defined in"}
						}
					}
					continue
				}
			}
			content, err := os.ReadFile(filepath.Join(repo, s))
			if err != nil {
				continue
			}
			for _, n := range names {
				if len(n) < scopeMinName {
					continue
				}
				if definesName(string(content), n) {
					inf := info[n]
					inf.textDef = true
					if inf.hit.file == "" {
						inf.hit = scopeHit{file: s, verb: "defined in"}
					}
				}
			}
			continue
		}
		lf, err := lang.load(s)
		if err != nil {
			continue
		}
		if lf.family == "" {
			for _, n := range names {
				if len(n) < scopeMinName {
					continue
				}
				if wordHit(lf.content, n) {
					inf := info[n]
					inf.textDef = true
					if inf.hit.file == "" {
						inf.hit = scopeHit{file: s, verb: "named in"}
					}
				}
			}
			continue
		}
		if lf.family == famMarkup {
			continue
		}
		for _, n := range names {
			if declares(lf.masked, n, lf.family) {
				inf := info[n]
				inf.langDecl = true
				if inf.fams == nil {
					inf.fams = map[string]bool{}
				}
				inf.fams[lf.family] = true
				if inf.hit.file == "" {
					inf.hit = scopeHit{file: s, verb: "declared in"}
				}
			}
		}
	}
	abapList := newAbapListCache(repo, kinds)
	var lines []string
	for _, n := range names {
		inf := info[n]
		if inf.hit.file == "" {
			continue
		}
		legacy := len(inf.defs) > 0 || inf.textDef
		files, err := gitx.Grep(repo, n, kinds)
		if err != nil {
			lines = append(lines, "scope: grep failed: "+err.Error())
			continue
		}
		inGrep := make(map[string]bool, len(files))
		seenCand := make(map[string]bool, len(files))
		var candidates []string
		for _, f := range files {
			inGrep[f] = true
			if !seenCand[f] {
				seenCand[f] = true
				candidates = append(candidates, f)
			}
		}
		if inf.fams[famAbap] {
			extras, err := abapList.get()
			if err != nil {
				lines = append(lines, "scope: grep failed: "+err.Error())
				continue
			}
			for _, f := range extras {
				if !seenCand[f] {
					seenCand[f] = true
					candidates = append(candidates, f)
				}
			}
		}
		var outside []string
		for _, f := range candidates {
			if inScopePath(scope, f) {
				continue
			}
			used := false
			if legacy && inGrep[f] && usesOutside(cache, f, n, inf.textDef, inf.defs) {
				used = true
			}
			if !used && inf.langDecl && langUse(lang, f, n, inf.fams) {
				used = true
			}
			if used {
				outside = append(outside, f)
			}
		}
		if len(outside) == 0 {
			continue
		}
		lines = append(lines, warnLine(n, inf.hit.file, inf.hit.verb, outside))
	}
	return lines
}

// inScopePath mirrors the flow rule: a file is inside when it equals a scope
// entry or lies under a directory entry at a path boundary.
func inScopePath(scope []string, file string) bool {
	for _, s := range scope {
		dir := path.Clean(s)
		if file == dir || strings.HasPrefix(file, dir+"/") {
			return true
		}
	}
	return false
}

// warnLine formats one warning: up to five outside files, the rest counted.
func warnLine(name, defFile, verb string, outside []string) string {
	rest := 0
	lim := len(outside)
	if lim > 5 {
		rest = lim - 5
		lim = 5
	}
	line := fmt.Sprintf("scope: %s (%s %s) is used outside the scope: %s", name, verb, defFile, strings.Join(outside[:lim], ", "))
	if rest > 0 {
		line += fmt.Sprintf(" (+%d more)", rest)
	}
	return line
}
