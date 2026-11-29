// Package unlisted lists the uses of the names a brief's diff block declares
// in files neither the diff nor the brief names (D-1786), as warnings only.
package unlisted

import (
	"fmt"
	"go/scanner"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
)

// The bounds: names followed, warning lines, files shown on one line.
const (
	maxNames = 40
	maxLines = 20
	maxFiles = 5
)

// anyDecl matches a declaration word and its name at any indentation (a
// Python method); topDecl matches const, let and var only at a line's start.
var (
	anyDecl = regexp.MustCompile(`\b(?:func|function|def|class|fn|sub|type|struct|interface|enum|trait|module|macro)[ \t]+([A-Za-z_][A-Za-z0-9_]*)`)
	topDecl = regexp.MustCompile(`^(?:const|let|var)[ \t]+([A-Za-z_][A-Za-z0-9_]*)`)
)

// skipNames are declared names whose uses say nothing about callers.
var skipNames = map[string]bool{"_": true, "init": true, "main": true}

// change is one declared name and the diff file that declares it.
type change struct{ name, file string }

// Lines is the report of one diff block: a heading with the names declared
// (and followed, when cut), then one warning per followed name used in files
// neither the diff nor the brief names, at most maxLines and a count line. No
// declared name gives no lines; a grep error is the last line. isSource picks
// the diff files read for names; grep lists the tracked files using a name.
func Lines(diff, brief string, isSource func(string) bool, grep func(string) ([]string, error)) []briefcheck.Line {
	changes, inDiff, cut := changedNames(diff, isSource)
	if len(changes) == 0 {
		return nil
	}
	declares := fmt.Sprintf("unlisted: names the diff block declares: %d", len(changes)+cut)
	if cut > 0 {
		declares += fmt.Sprintf(", followed: %d (cap %d)", len(changes), maxNames)
	}
	var warns []briefcheck.Line
	used := 0
	for _, c := range changes {
		hits, err := grep(c.name)
		if err != nil {
			return []briefcheck.Line{{Tag: briefcheck.TagOK, Text: declares + "; the search stopped:"},
				warn("unlisted: grep failed: " + strings.ReplaceAll(strings.TrimSpace(err.Error()), "\n", "; "))}
		}
		var out []string
		for _, f := range hits {
			if !inDiff[f] && !namesFile(brief, f) {
				out = append(out, f)
			}
		}
		if len(out) > 0 {
			if used++; used <= maxLines {
				warns = append(warns, warn(useLine(c, out)))
			}
		}
	}
	head := declares + "; every use is in the diff's files or in a file the brief names"
	if cut > 0 {
		head = declares + "; every use of the names followed is in the diff's files or in a file the brief names"
	}
	if used > 0 {
		head = fmt.Sprintf("%s; %d used in files neither the diff nor the brief names (warnings, not findings):", declares, used)
	}
	lines := append([]briefcheck.Line{{Tag: briefcheck.TagOK, Text: head}}, warns...)
	if used > maxLines {
		lines = append(lines, warn(fmt.Sprintf("unlisted: ... and %d more names with unlisted uses (cap %d lines)", used-maxLines, maxLines)))
	}
	return lines
}

func warn(text string) briefcheck.Line { return briefcheck.Line{Tag: briefcheck.TagWarn, Text: text} }

// useLine is one warning: up to maxFiles files, the rest counted.
func useLine(c change, files []string) string {
	more := ""
	if len(files) > maxFiles {
		files, more = files[:maxFiles], fmt.Sprintf(" (+%d more)", len(files)-maxFiles)
	}
	return fmt.Sprintf("unlisted: %s (%s) is used in files neither the diff nor the brief names: %s%s", c.name, c.file, strings.Join(files, ", "), more)
}

// namesFile reports whether the brief names file: its base name stands with
// no file-name byte on either side, a sentence-ending "." allowed after it.
func namesFile(brief, file string) bool {
	base := path.Base(file)
	for i := 0; ; {
		j := strings.Index(brief[i:], base)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(base)
		after := brief[end:] + "  "
		if (start == 0 || !nameByte(brief[start-1])) && (!nameByte(after[0]) || after[0] == '.' && !nameByte(after[1])) {
			return true
		}
		i = start + 1
	}
}

// nameByte reports whether b can be part of a file name.
func nameByte(b byte) bool {
	return b == '_' || b == '.' || b == '-' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// changedNames reads the diff block: every file it touches, and the names
// declared in each hunk header and on its changed lines of the files isSource
// accepts, once each in first-seen order, cut at maxNames (cut counts the
// rest). A Go hunk's new and old sides are scanned whole, so a declaration
// word inside a multi-line string or comment declares nothing.
func changedNames(diff string, isSource func(string) bool) (changes []change, files map[string]bool, cut int) {
	files, seen := map[string]bool{}, map[string]bool{}
	file, use := "", false
	var old, cur goSide
	add := func(names []string) {
		for _, n := range names {
			if skipNames[n] || seen[n] {
				continue
			}
			seen[n] = true
			if len(changes) == maxNames {
				cut++
				continue
			}
			changes = append(changes, change{name: n, file: file})
		}
	}
	flush := func() {
		add(goDeclared(cur.src, cur.changed...))
		add(goDeclared(old.src, old.changed...))
		old, cur = goSide{}, goSide{}
	}
	for _, line := range strings.Split(diff, "\n") {
		isGo := path.Ext(file) == ".go"
		switch {
		case strings.HasPrefix(line, "diff --git "):
			flush()
			file = ""
			if a, b, ok := diffPaths(strings.TrimPrefix(line, "diff --git ")); ok {
				files[a], files[b], file = true, true, b
			}
			use = file != "" && isSource(file)
		case !use:
		case strings.HasPrefix(line, "@@"):
			flush()
			header := ""
			if i := strings.Index(line[2:], "@@"); i >= 0 {
				header = strings.TrimSpace(line[2+i+2:])
			}
			if isGo {
				add(goDeclared(header, 1))
			} else {
				add(wordDeclared(header))
			}
		case isGo:
			if !strings.HasPrefix(line, "+") {
				old.put(line, strings.HasPrefix(line, "-"))
			}
			if !strings.HasPrefix(line, "-") {
				cur.put(line, strings.HasPrefix(line, "+"))
			}
		case strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-"):
			add(wordDeclared(line[1:]))
		}
	}
	flush()
	return changes, files, cut
}

// goSide is one side of a Go hunk as source text, and its changed lines.
type goSide struct {
	src     string
	lines   int
	changed []int
}

// put adds one diff line, its first byte (" ", "+" or "-") dropped.
func (s *goSide) put(line string, changed bool) {
	if line == "" || strings.HasPrefix(line, "\\") {
		return
	}
	s.lines++
	s.src += line[1:] + "\n"
	if changed {
		s.changed = append(s.changed, s.lines)
	}
}

// diffPaths reads the two paths of a "diff --git" header, unquoting the ones
// Git writes in C-style quotes (a space or a byte outside ASCII).
func diffPaths(rest string) (a, b string, ok bool) {
	switch i := strings.Index(rest, ` "b/`); {
	case strings.HasPrefix(rest, `"`):
		a, rest, ok = unquote(rest)
		rest = strings.TrimPrefix(rest, " ")
	case i >= 0:
		a, rest, ok = rest[:i], rest[i+1:], true
	default:
		a, b, ok = strings.Cut(rest, " b/")
		return strings.TrimPrefix(a, "a/"), b, ok
	}
	if b = rest; ok && strings.HasPrefix(rest, `"`) {
		b, _, ok = unquote(rest)
	}
	return strings.TrimPrefix(a, "a/"), strings.TrimPrefix(b, "b/"), ok
}

// unquote reads one Git-quoted path at the start of s and returns the rest.
func unquote(s string) (string, string, bool) {
	for i := 1; i < len(s); i++ {
		if s[i] == '\\' {
			i++
		} else if s[i] == '"' {
			u, err := strconv.Unquote(s[:i+1])
			return u, s[i+1:], err == nil
		}
	}
	return "", "", false
}

// goDeclared scans src as Go tokens and returns, for each changed line, the
// name of a func or method, or of a single type, const or var spec, that
// starts in its first column. Comments and strings are single tokens or
// skipped, so they declare nothing; an indented declaration is local.
func goDeclared(src string, changed ...int) []string {
	fset := token.NewFileSet()
	file := fset.AddFile("", -1, len(src))
	var s scanner.Scanner
	s.Init(file, []byte(src), nil, 0)
	type tok struct {
		pos token.Position
		tok token.Token
		lit string
	}
	var toks []tok
	for pos, t, lit := s.Scan(); t != token.EOF; pos, t, lit = s.Scan() {
		toks = append(toks, tok{fset.Position(pos), t, lit})
	}
	var names []string
	for k, t := range toks {
		if t.pos.Column != 1 || !slices.Contains(changed, t.pos.Line) {
			continue
		}
		i := k + 1
		switch t.tok {
		case token.FUNC:
			if i < len(toks) && toks[i].tok == token.LPAREN {
				for depth := 0; i < len(toks); i++ {
					if toks[i].tok == token.LPAREN {
						depth++
					} else if toks[i].tok == token.RPAREN {
						if depth--; depth == 0 {
							i++
							break
						}
					}
				}
			}
		case token.TYPE, token.CONST, token.VAR:
		default:
			continue
		}
		if i < len(toks) && toks[i].tok == token.IDENT && toks[i].pos.Line == t.pos.Line {
			names = append(names, toks[i].lit)
		}
	}
	return names
}

// wordDeclared reads one line of any language through its declaration words.
func wordDeclared(text string) []string {
	var names []string
	for _, m := range anyDecl.FindAllStringSubmatch(text, -1) {
		names = append(names, m[1])
	}
	if m := topDecl.FindStringSubmatch(text); m != nil {
		names = append(names, m[1])
	}
	return names
}
