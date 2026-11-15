package app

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

// scopeMaxFiles caps the .go files read from one directory scope entry.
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
// most once, in first-seen order, at most scopeMaxNames.
func briefIdentifiers(brief string) []string {
	seen := map[string]bool{}
	var names []string
	add := func(s string) {
		if !isGoIdentifier(s) || seen[s] || len(names) == scopeMaxNames {
			return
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

// scopeDefFiles lists the scope's Go files for the "defines" side: a .go file
// entry as it is, and the .go files of a directory entry, test files skipped,
// at most scopeMaxFiles per entry.
func scopeDefFiles(repo string, scope []string) []string {
	var files []string
	for _, s := range scope {
		if strings.HasSuffix(s, ".go") {
			files = append(files, s)
			continue
		}
		root := filepath.Join(repo, s)
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			continue
		}
		n := 0
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			rel, err := filepath.Rel(repo, p)
			if err != nil {
				return nil
			}
			files = append(files, filepath.ToSlash(rel))
			n++
			if n == scopeMaxFiles {
				return fs.SkipAll
			}
			return nil
		})
	}
	return files
}

// scopeWarnings lists, one line each, the identifiers the brief names that
// the scope defines and that files outside the scope use. It never refuses
// the run and writes no ledger; a git error becomes one "grep failed" line
// and the check goes on.
func scopeWarnings(repo, brief string, scope []string) []string {
	if len(scope) == 0 {
		return nil
	}
	names := briefIdentifiers(brief)
	// Which scope .go file defines which name.
	defined := map[string]string{}
	for _, s := range scopeDefFiles(repo, scope) {
		content, err := os.ReadFile(filepath.Join(repo, s))
		if err != nil {
			continue
		}
		for _, n := range names {
			if defined[n] == "" && definesName(string(content), n) {
				defined[n] = s
			}
		}
	}
	var lines []string
	for _, n := range names {
		defFile, ok := defined[n]
		if !ok {
			continue
		}
		files, err := gitx.Grep(repo, n)
		if err != nil {
			lines = append(lines, "scope: grep failed: "+err.Error())
			continue
		}
		var outside []string
		for _, f := range files {
			if !inScopePath(scope, f) {
				outside = append(outside, f)
			}
		}
		if len(outside) == 0 {
			continue
		}
		lines = append(lines, warnLine(n, defFile, outside))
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
func warnLine(name, defFile string, outside []string) string {
	rest := 0
	lim := len(outside)
	if lim > 5 {
		rest = lim - 5
		lim = 5
	}
	line := fmt.Sprintf("scope: %s (defined in %s) is used outside the scope: %s", name, defFile, strings.Join(outside[:lim], ", "))
	if rest > 0 {
		line += fmt.Sprintf(" (+%d more)", rest)
	}
	return line
}
