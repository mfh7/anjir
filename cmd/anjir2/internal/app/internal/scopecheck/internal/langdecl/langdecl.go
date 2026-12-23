// Package langdecl tells, for the non-Go languages the scope check knows,
// whether a file declares or uses a name. It masks comments and strings, reads
// declaration forms per language family and never fails a check: a file it
// cannot read holds no use.
package langdecl

import (
	"bytes"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/internal/gitx"
)

// Language families the scope check follows by declaration instead of by word.
const (
	famJS     = "js"
	famPy     = "py"
	famRs     = "rs"
	famSh     = "sh"
	FamAbap   = "abap"
	famJVM    = "jvm"
	famCLike  = "c"
	famRb     = "rb"
	famPhp    = "php"
	famSwift  = "swift"
	FamMarkup = "markup"
)

// MinName is the shortest identifier the fallback word rule follows: a
// name of one or two letters, such as a loop variable or a module alias, is in
// too many files to say anything (GitHub issue #55).
const MinName = 3

// FamilyOf maps a file path to its language family; an unknown extension
// returns the empty string and keeps the word rule.
func FamilyOf(file string) string {
	switch strings.ToLower(path.Ext(file)) {
	case ".js", ".mjs", ".cjs", ".jsx", ".ts", ".tsx":
		return famJS
	case ".py":
		return famPy
	case ".rs":
		return famRs
	case ".sh", ".bash":
		return famSh
	case ".abap":
		return FamAbap
	case ".java", ".kt", ".cs":
		return famJVM
	case ".c", ".h", ".cc", ".cpp", ".hpp":
		return famCLike
	case ".rb":
		return famRb
	case ".php":
		return famPhp
	case ".swift":
		return famSwift
	case ".xml", ".html":
		return FamMarkup
	}
	return ""
}

// Mask blanks comments and string contents of one family with spaces, keeping
// newlines and the text where names live: markup attributes, shell and
// JavaScript template strings.
func Mask(text, family string) string {
	if family == "" {
		return text
	}
	b := []byte(text)
	out := make([]byte, len(b))
	copy(out, b)
	n := len(b)
	blank := func(start, end int) {
		if end > n {
			end = n
		}
		for k := start; k < end; k++ {
			if out[k] != '\n' && out[k] != '\r' {
				out[k] = ' '
			}
		}
	}
	eol := func(i int) int {
		if j := bytes.IndexByte(b[i:], '\n'); j >= 0 {
			return i + j
		}
		return n
	}
	find := func(pos int, seq string) int {
		if pos > n {
			return -1
		}
		if j := bytes.Index(b[pos:], []byte(seq)); j >= 0 {
			return pos + j
		}
		return -1
	}
	// lineString masks one single-line quoted string starting at i.
	lineString := func(i int, quote byte) int {
		for j := i + 1; j < n && b[j] != '\n'; j++ {
			if b[j] == '\\' {
				if j+1 < n && b[j+1] != '\n' {
					j++
					continue
				}
				break
			}
			if b[j] == quote {
				blank(i, j+1)
				return j + 1
			}
		}
		end := eol(i)
		blank(i, end)
		return end
	}

	if family == FamMarkup {
		for i := 0; i < n; {
			if i+4 <= n && string(b[i:i+4]) == "<!--" {
				end := find(i+4, "-->")
				if end < 0 {
					end = n
				} else {
					end += 3
				}
				blank(i, end)
				i = end
				continue
			}
			i++
		}
		return string(out)
	}
	if family == famSh {
		for i := 0; i < n; i++ {
			if b[i] == '#' && (i == 0 || b[i-1] == '\n' || b[i-1] == ' ' || b[i-1] == '\t') {
				end := eol(i)
				blank(i, end)
				i = end - 1
			}
		}
		return string(out)
	}
	if family == FamAbap {
		for i := 0; i < n; {
			if ((i == 0 || b[i-1] == '\n') && b[i] == '*') || b[i] == '"' {
				end := eol(i)
				blank(i, end)
				i = end
				continue
			}
			if b[i] == '\'' || b[i] == '`' {
				quote := b[i]
				closed := -1
				for j := i + 1; j < n && b[j] != '\n'; j++ {
					if b[j] == quote {
						if quote == '\'' && j+1 < n && b[j+1] == '\'' {
							j++
							continue
						}
						closed = j
						break
					}
				}
				if closed >= 0 {
					blank(i, closed+1)
					i = closed + 1
				} else {
					end := eol(i)
					blank(i, end)
					i = end
				}
				continue
			}
			i++
		}
		return string(out)
	}
	if family == famPy {
		for i := 0; i < n; {
			if b[i] == '#' {
				end := eol(i)
				blank(i, end)
				i = end
				continue
			}
			if b[i] == '"' || b[i] == '\'' {
				quote := b[i]
				if i+2 < n && b[i+1] == quote && b[i+2] == quote {
					triple := string([]byte{quote, quote, quote})
					if closeIdx := find(i+3, triple); closeIdx >= 0 {
						blank(i, closeIdx+3)
						i = closeIdx + 3
					} else {
						end := eol(i)
						blank(i, end)
						i = end
					}
					continue
				}
				i = lineString(i, quote)
				continue
			}
			i++
		}
		return string(out)
	}

	lineComment := family == famJS || family == famRs || family == famJVM ||
		family == famCLike || family == famPhp || family == famSwift
	hashComment := family == famRb || family == famPhp
	for i := 0; i < n; {
		switch {
		case lineComment && i+1 < n && b[i] == '/' && b[i+1] == '/':
			end := eol(i)
			blank(i, end)
			i = end
		case lineComment && i+1 < n && b[i] == '/' && b[i+1] == '*':
			end := find(i+2, "*/")
			if end < 0 {
				end = n
			} else {
				end += 2
			}
			blank(i, end)
			i = end
		case hashComment && b[i] == '#':
			end := eol(i)
			blank(i, end)
			i = end
		case family == famJS && b[i] == '`':
			j := i + 1
			for j < n && b[j] != '`' {
				if b[j] == '\\' {
					j++
				}
				j++
			}
			if j < n {
				i = j + 1
			} else {
				end := eol(i)
				blank(i, end)
				i = end
			}
		case family == famRs && rawStringEnd(text, i) > i:
			end := rawStringEnd(text, i)
			blank(i, end)
			i = end
		case family == famRs && b[i] == '\'':
			if i+3 < n && b[i+1] == '\\' && b[i+3] == '\'' {
				blank(i, i+4)
				i += 4
			} else if i+2 < n && b[i+2] == '\'' && b[i+1] != '\n' {
				blank(i, i+3)
				i += 3
			} else {
				i++
			}
		case b[i] == '"' || (b[i] == '\'' && family != famRs):
			if family == famRs {
				closed := -1
				for j := i + 1; j < n; j++ {
					if b[j] == '\\' {
						j++
						continue
					}
					if b[j] == '"' {
						closed = j
						break
					}
				}
				if closed >= 0 {
					blank(i, closed+1)
					i = closed + 1
				} else {
					end := eol(i)
					blank(i, end)
					i = end
				}
			} else {
				i = lineString(i, b[i])
			}
		default:
			i++
		}
	}
	return string(out)
}

// rawStringEnd returns the end of the Rust raw string that opens at i, or i when
// none does. Its delimiter is a quote and as many # as it opened with, and a
// backslash escapes nothing. One that never closes ends with its line.
func rawStringEnd(s string, i int) int {
	if s[i] != 'r' || i > 0 && IsWordByte(s[i-1]) && (s[i-1] != 'b' || i > 1 && IsWordByte(s[i-2])) {
		return i
	}
	open := i + 1
	for open < len(s) && s[open] == '#' {
		open++
	}
	if open >= len(s) || s[open] != '"' {
		return i
	}
	closing := "\"" + s[i+1:open]
	if j := strings.Index(s[open+1:], closing); j >= 0 {
		return open + 1 + j + len(closing)
	}
	if j := strings.IndexByte(s[open:], '\n'); j >= 0 {
		return open + j
	}
	return len(s)
}

var langDeclarations = map[string]map[string]bool{
	famJS:    {"function": true, "class": true, "interface": true, "type": true, "enum": true, "namespace": true},
	famPy:    {"def": true, "class": true},
	famRs:    {"fn": true, "struct": true, "enum": true, "trait": true, "type": true, "mod": true, "union": true, "macro_rules!": true},
	famSh:    {"function": true},
	FamAbap:  {"method": true, "methods": true, "form": true, "class": true, "function": true, "interface": true, "type": true, "types": true},
	famJVM:   {"class": true, "interface": true, "enum": true, "fun": true, "type": true, "record": true, "struct": true},
	famCLike: {"struct": true, "enum": true, "union": true, "class": true, "type": true, "func": true, "namespace": true},
	famRb:    {"def": true, "class": true, "module": true},
	famPhp:   {"function": true, "class": true, "interface": true, "trait": true, "enum": true},
	famSwift: {"func": true, "class": true, "struct": true, "enum": true, "protocol": true, "typealias": true, "extension": true, "actor": true},
}

var langKeywords = map[string]bool{
	"if": true, "else": true, "for": true, "while": true, "switch": true,
	"catch": true, "return": true, "match": true, "new": true, "throw": true,
	"case": true, "default": true, "do": true, "try": true, "finally": true,
	"break": true, "continue": true, "goto": true, "await": true, "yield": true,
	"typeof": true, "sizeof": true, "delete": true, "in": true, "is": true,
	"as": true, "instanceof": true, "go": true, "defer": true, "select": true,
}

var methodModifiers = map[string]bool{
	"async": true, "static": true, "get": true, "set": true,
	"public": true, "private": true, "protected": true,
	"final": true, "override": true, "sync": true,
}

func tokenAt(s string, i int) (string, int) {
	start := i
	for i < len(s) && IsWordByte(s[i]) {
		i++
	}
	tok := s[start:i]
	if tok == "macro_rules" && i < len(s) && s[i] == '!' {
		i++
		tok += "!"
	}
	return tok, i
}

func skipSpaceTab(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

func nameMatchesAt(s string, pos int, name string, fold bool) bool {
	if pos < 0 || pos+len(name) > len(s) {
		return false
	}
	if pos > 0 && IsWordByte(s[pos-1]) {
		return false
	}
	got := s[pos : pos+len(name)]
	if fold && !equalFoldASCII(got, name) || !fold && got != name {
		return false
	}
	end := pos + len(name)
	return end >= len(s) || !IsWordByte(s[end])
}

func hasWordPrefix(s, word string) bool {
	return strings.HasPrefix(s, word) && (len(s) == len(word) || !IsWordByte(s[len(word)]))
}

func keywordDeclLine(line, name, family string) bool {
	words := langDeclarations[family]
	if len(words) == 0 {
		return false
	}
	fold := family == FamAbap
	for i := 0; i < len(line); {
		if !IsWordByte(line[i]) {
			i++
			continue
		}
		tok, j := tokenAt(line, i)
		key := tok
		if fold {
			key = strings.ToLower(key)
		}
		if words[key] {
			k := j
			if tok == "function" && k < len(line) && line[k] == '*' {
				k++
			}
			if k < len(line) && (line[k] == ' ' || line[k] == '\t') {
				at := skipSpaceTab(line, k)
				if nameMatchesAt(line, at, name, fold) && (family != famJS || tok != "type" || typeAliasAt(line, at+len(name))) {
					return true
				}
			}
		}
		i = j
	}
	return false
}

// typeAliasAt reports whether a TypeScript type name that ends at i is declared
// there: "=" or its type parameters follow. An import only names the type.
func typeAliasAt(line string, i int) bool {
	i = skipSpaceTab(line, i)
	return i < len(line) && (line[i] == '=' || line[i] == '<')
}

func lineStartVarDecl(line, name string, fold bool, family string) bool {
	if family == FamAbap || family == FamMarkup {
		return false
	}
	t := strings.TrimLeft(line, " \t")
	for {
		switch {
		case hasWordPrefix(t, "export"):
			t = strings.TrimLeft(t[len("export"):], " \t")
		case hasWordPrefix(t, "default"):
			t = strings.TrimLeft(t[len("default"):], " \t")
		case hasWordPrefix(t, "declare"):
			t = strings.TrimLeft(t[len("declare"):], " \t")
		case strings.HasPrefix(t, "pub"):
			if len(t) > 3 && t[3] == '(' {
				idx := strings.IndexByte(t[3:], ')')
				if idx < 0 {
					goto prefixDone
				}
				t = strings.TrimLeft(t[3+idx+1:], " \t")
				continue
			}
			if len(t) == 3 || t[3] == ' ' || t[3] == '\t' {
				t = strings.TrimLeft(t[3:], " \t")
				continue
			}
			goto prefixDone
		default:
			goto prefixDone
		}
	}
prefixDone:
	if t == "" || !IsWordByte(t[0]) {
		return false
	}
	tok, j := tokenAt(t, 0)
	key := tok
	if fold {
		key = strings.ToLower(key)
	}
	switch key {
	case "const", "let", "var", "static":
	default:
		return false
	}
	if j >= len(t) || (t[j] != ' ' && t[j] != '\t') {
		return false
	}
	k := skipSpaceTab(t, j)
	if family == famRs && (key == "let" || key == "static") &&
		hasWordPrefix(t[k:], "mut") && k+3 < len(t) && (t[k+3] == ' ' || t[k+3] == '\t') {
		k = skipSpaceTab(t, k+3)
	}
	return nameMatchesAt(t, k, name, fold)
}

func col0AssignDecl(line, name string, fold bool, family string) bool {
	if family == famSh {
		for _, word := range []string{"export", "readonly"} {
			if rest, ok := strings.CutPrefix(line, word); ok && strings.TrimLeft(rest, " \t") != rest {
				line = strings.TrimLeft(rest, " \t")
			}
		}
	}
	if family != famPy && family != famSh || !nameMatchesAt(line, 0, name, fold) {
		return false
	}
	k := skipSpaceTab(line, len(name))
	if family == famPy && k < len(line) && line[k] == ':' {
		j := k + 1
		for j < len(line) && line[j] != '=' {
			j++
		}
		if j >= len(line) || strings.TrimSpace(line[k+1:j]) == "" {
			return false
		}
		k = j
	}
	if k >= len(line) || line[k] != '=' {
		return false
	}
	return k+1 >= len(line) || line[k+1] != '='
}

func matchingParen(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func methodLineDeclares(line, name string, fold bool) bool {
	t := strings.TrimLeft(line, " \t")
	for t != "" && IsWordByte(t[0]) {
		tok, j := tokenAt(t, 0)
		key := tok
		if fold {
			key = strings.ToLower(key)
		}
		if !methodModifiers[key] || j >= len(t) || (t[j] != ' ' && t[j] != '\t') {
			break
		}
		t = strings.TrimLeft(t[j:], " \t")
	}
	if !nameMatchesAt(t, 0, name, fold) {
		return false
	}
	j := skipSpaceTab(t, len(name))
	if j >= len(t) || t[j] != '(' {
		return false
	}
	closeIdx := matchingParen(t, j)
	if closeIdx < 0 {
		return false
	}
	k := skipSpaceTab(t, closeIdx+1)
	return k < len(t) && t[k] == '{'
}

func objectMemberDeclares(line, name string, fold bool) bool {
	t := strings.TrimLeft(line, " \t")
	if hasWordPrefix(t, "async") {
		t = strings.TrimLeft(t[len("async"):], " \t")
	}
	if !nameMatchesAt(t, 0, name, fold) {
		return false
	}
	j := skipSpaceTab(t, len(name))
	if j >= len(t) || t[j] != ':' {
		return false
	}
	j = skipSpaceTab(t, j+1)
	if hasWordPrefix(t[j:], "async") {
		j = skipSpaceTab(t, j+len("async"))
	}
	if hasWordPrefix(t[j:], "function") {
		return true
	}
	if j < len(t) && t[j] == '(' {
		closeIdx := matchingParen(t, j)
		if closeIdx < 0 {
			return false
		}
		return strings.HasPrefix(t[skipSpaceTab(t, closeIdx+1):], "=>")
	}
	return false
}

func dotAssignLineDeclares(line, name, family string) bool {
	if family != famJS {
		return false
	}
	for i := 0; i+len(name) <= len(line); {
		idx := strings.Index(line[i:], name)
		if idx < 0 {
			return false
		}
		pos := i + idx
		if nameMatchesAt(line, pos, name, false) {
			k := skipSpaceTab(line, pos+len(name))
			if k < len(line) && line[k] == '=' && (k+1 >= len(line) || line[k+1] != '=') && pos > 0 && line[pos-1] == '.' {
				end := pos - 1
				start := end
				for start > 0 && IsWordByte(line[start-1]) {
					start--
				}
				if tok := line[start:end]; tok == "exports" || tok == "prototype" {
					return true
				}
			}
		}
		i = pos + 1
	}
	return false
}

func typedLineDeclares(line, name string) bool {
	for i := 0; i+len(name) <= len(line); {
		idx := strings.Index(line[i:], name)
		if idx < 0 {
			return false
		}
		pos := i + idx
		if nameMatchesAt(line, pos, name, false) {
			before := line[:pos]
			if !strings.ContainsAny(before, "=.") && !strings.Contains(before, "(") {
				words, bad := false, false
				for j := 0; j < len(before); {
					if !IsWordByte(before[j]) {
						j++
						continue
					}
					tok, next := tokenAt(before, j)
					words = true
					if langKeywords[strings.ToLower(tok)] {
						bad = true
						break
					}
					j = next
				}
				if words && !bad {
					k := skipSpaceTab(line, pos+len(name))
					if k < len(line) && line[k] == '(' {
						if closeIdx := matchingParen(line, k); closeIdx >= 0 && !strings.Contains(line[closeIdx+1:], ";") {
							return true
						}
					}
				}
			}
		}
		i = pos + 1
	}
	return false
}

// Declares reports whether masked text declares name in family. Markup has no
// declaration words, so it never declares a name.
func Declares(masked, name, family string) bool {
	if family == "" || family == FamMarkup || name == "" {
		return false
	}
	fold := family == FamAbap
	key := name
	if fold {
		key = strings.ToLower(key)
	}
	if langKeywords[key] {
		return false
	}
	for _, line := range strings.Split(masked, "\n") {
		if keywordDeclLine(line, name, family) ||
			lineStartVarDecl(line, name, fold, family) ||
			col0AssignDecl(line, name, fold, family) ||
			methodLineDeclares(line, name, fold) ||
			objectMemberDeclares(line, name, fold) ||
			(family == famJVM || family == famCLike) && typedLineDeclares(line, name) ||
			dotAssignLineDeclares(line, name, family) {
			return true
		}
	}
	return false
}

// Cache reads and masks each non-Go file at most once per Warnings call.
type Cache struct {
	repo  string
	files map[string]*File
}

// File is one read file: its text, the text with comments and strings masked,
// and its language family.
type File struct {
	Content string
	Masked  string
	Family  string
	err     error
}

// NewCache returns an empty cache over the files of repo.
func NewCache(repo string) *Cache {
	return &Cache{repo: repo, files: map[string]*File{}}
}

// Load reads and masks the file rel once; a failed read is kept as well.
func (c *Cache) Load(rel string) (*File, error) {
	if lf, ok := c.files[rel]; ok {
		return lf, lf.err
	}
	lf := &File{}
	content, err := os.ReadFile(filepath.Join(c.repo, filepath.FromSlash(rel)))
	if err != nil {
		lf.err = err
		c.files[rel] = lf
		return lf, err
	}
	lf.Content = string(content)
	lf.Family = FamilyOf(rel)
	lf.Masked = Mask(lf.Content, lf.Family)
	c.files[rel] = lf
	return lf, nil
}

func wordHitFold(content, name string, fold bool) bool {
	if !fold {
		return WordHit(content, name)
	}
	if name == "" {
		return false
	}
	for i := 0; i+len(name) <= len(content); i++ {
		if !equalFoldASCII(content[i:i+len(name)], name) {
			continue
		}
		end := i + len(name)
		if (i == 0 || !IsWordByte(content[i-1])) && (end == len(content) || !IsWordByte(content[end])) {
			return true
		}
	}
	return false
}

func hasUseShape(masked, name string, fold bool) bool {
	if name == "" {
		return false
	}
	for i := 0; i+len(name) <= len(masked); i++ {
		got := masked[i : i+len(name)]
		if fold && !equalFoldASCII(got, name) || !fold && got != name {
			continue
		}
		if i > 0 && IsWordByte(masked[i-1]) {
			continue
		}
		end := i + len(name)
		if end < len(masked) && IsWordByte(masked[end]) {
			continue
		}
		if end < len(masked) && masked[end] == '(' ||
			i > 0 && masked[i-1] == '.' ||
			i >= 2 && masked[i-1] == ':' && masked[i-2] == ':' {
			return true
		}
	}
	return false
}

// Use reports whether an outside file uses a name declared in a non-Go
// scope file by the family rule.
func Use(c *Cache, file, name string, fams map[string]bool) bool {
	if strings.HasSuffix(file, ".go") {
		return false
	}
	fam := FamilyOf(file)
	if fam == "" {
		return len(name) >= MinName
	}
	if !(fams[fam] || fam == FamMarkup || fam == famSh) {
		return false
	}
	lf, err := c.Load(file)
	if err != nil {
		return false
	}
	if Declares(lf.Masked, name, fam) {
		return false
	}
	if len(name) < MinName {
		return hasUseShape(lf.Masked, name, fam == FamAbap)
	}
	return wordHitFold(lf.Masked, name, fam == FamAbap)
}

// AbapList reads the .abap source files of the repository once per
// Warnings call.
type AbapList struct {
	repo   string
	kinds  gitx.FileKinds
	loaded bool
	files  []string
	err    error
}

// NewAbapList returns an unread list over the source files of repo.
func NewAbapList(repo string, kinds gitx.FileKinds) *AbapList {
	return &AbapList{repo: repo, kinds: kinds}
}

// Get returns the .abap source files, read at the first call.
func (c *AbapList) Get() ([]string, error) {
	if !c.loaded {
		c.loaded = true
		files, err := gitx.GrepFixed(c.repo, "", c.kinds)
		if err != nil {
			c.err = err
			return nil, err
		}
		for _, f := range files {
			if FamilyOf(f) == FamAbap {
				c.files = append(c.files, f)
			}
		}
	}
	return c.files, c.err
}

// WordHit reports whether content holds name as a whole word, the git grep -w
// rule: the neighbours are not letters, digits or "_".
func WordHit(content, name string) bool {
	for i := 0; ; {
		j := strings.Index(content[i:], name)
		if j < 0 {
			return false
		}
		start := i + j
		end := start + len(name)
		if (start == 0 || !IsWordByte(content[start-1])) && (end == len(content) || !IsWordByte(content[end])) {
			return true
		}
		i = start + 1
	}
}

// IsWordByte reports whether b is a word byte in the git grep -w sense.
func IsWordByte(b byte) bool {
	return b == '_' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
