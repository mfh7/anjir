// Package runcheck checks the go test commands a brief quotes against the
// repository: each -run name and each required test against the packages the
// commands run. It reads no command and writes nothing.
package runcheck

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/textcheck"
)

// Repo is what the check needs from the repository: the fixed-string search
// and the test-file rule. It takes and returns repository-relative paths.
type Repo struct {
	GrepFixed func(text string) ([]string, error)
	IsTest    func(path string) bool
}

// goTest is one `go test` command a brief quotes: the span it came from, the
// packages it runs, and the test names of its -run filter.
type goTest struct {
	span string
	pkgs []pkgArg
	run  []string
}

// pkgArg is one package argument of a go test command, as a repository-relative
// directory ("" is the root); tree marks a "/..." pattern that also runs every
// directory below it.
type pkgArg struct {
	dir  string
	tree bool
}

// valueFlags are the go test flags whose value may follow as the next word.
var valueFlags = map[string]bool{
	"count": true, "timeout": true, "skip": true, "tags": true, "p": true, "cpu": true,
	"parallel": true, "bench": true, "benchtime": true, "coverprofile": true,
	"covermode": true, "coverpkg": true, "o": true, "exec": true, "shuffle": true,
}

// Runs checks the brief's quoted `go test` commands against the files that
// declare the tests they name: a -run name declared only outside the packages
// its command runs is a warning, and so is a required test declared only
// outside every package the commands run. A name no test file declares yet is
// not read. A command with a package argument that is not a "./" path is not
// read. A brief with no go test command gets one skip line: other languages'
// test commands are not read. goTests says which lines are read. git grep runs
// without a deadline, as in the tests and pins checks of the same command.
func Runs(text []byte, l briefcheck.Launch, r Repo) []briefcheck.Line {
	cmds := goTests(text, l.Line)
	if len(cmds) == 0 {
		return []briefcheck.Line{{Tag: briefcheck.TagSkip, Text: "runs: no go test command"}}
	}
	decl := map[string][]string{}
	dirsOf := func(name string) ([]string, error) {
		if dirs, ok := decl[name]; ok {
			return dirs, nil
		}
		files, err := r.GrepFixed("func " + name + "(")
		if err != nil {
			return nil, err
		}
		var dirs []string
		for _, f := range files {
			if !r.IsTest(f) {
				continue
			}
			dir := path.Dir(f)
			if dir == "." {
				dir = ""
			}
			dirs = append(dirs, dir)
		}
		decl[name] = dirs
		return dirs, nil
	}
	var out []briefcheck.Line
	for _, c := range cmds {
		for _, name := range c.run {
			dirs, err := dirsOf(name)
			if err != nil {
				return []briefcheck.Line{{Tag: briefcheck.TagFail, Text: "runs: grep failed: " + err.Error()}}
			}
			if len(dirs) > 0 && !anyCovered([]goTest{c}, dirs) {
				out = append(out, briefcheck.Line{Tag: briefcheck.TagWarn, Text: fmt.Sprintf(
					"runs: %s in the -run of %q is declared in %s, a package that command does not run",
					name, c.span, dirName(dirs[0]))})
			}
		}
	}
	for _, name := range l.RequiredTests {
		dirs, err := dirsOf(name)
		if err != nil {
			return []briefcheck.Line{{Tag: briefcheck.TagFail, Text: "runs: grep failed: " + err.Error()}}
		}
		if len(dirs) > 0 && !anyCovered(cmds, dirs) {
			out = append(out, briefcheck.Line{Tag: briefcheck.TagWarn, Text: fmt.Sprintf(
				"runs: required test %s is declared in %s, a package no quoted go test command runs",
				name, dirName(dirs[0]))})
		}
	}
	if len(out) == 0 {
		return []briefcheck.Line{{Tag: briefcheck.TagOK, Text: fmt.Sprintf(
			"runs: %d go test commands; every -run name and required test is in a package they run", len(cmds))}}
	}
	return out
}

// anyCovered reports whether one of the commands runs one of the directories.
func anyCovered(cmds []goTest, dirs []string) bool {
	for _, c := range cmds {
		for _, p := range c.pkgs {
			for _, d := range dirs {
				if d == p.dir || (p.tree && (p.dir == "" || strings.HasPrefix(d, p.dir+"/"))) {
					return true
				}
			}
		}
	}
	return false
}

// dirName prints a repository-relative directory, the root as ".".
func dirName(dir string) string {
	if dir == "" {
		return "."
	}
	return dir
}

// goTests reads every go test command the brief quotes, in brief order: those
// in backtick spans outside fences and the launch line, then every line without
// a backtick in a section whose heading starts with "## Acceptance", fenced
// lines included. A span or line may hold several commands joined by && or ;,
// and a command may sit inside a "$(...)" substitution.
func goTests(text []byte, launchLine int) []goTest {
	var out []goTest
	for _, s := range textcheck.Spans(text, launchLine) {
		out = append(out, commandsIn(s)...)
	}
	inAcceptance := false
	for i, line := range strings.Split(string(text), "\n") {
		if strings.HasPrefix(line, "## ") {
			inAcceptance = strings.HasPrefix(line, "## Acceptance")
			continue
		}
		if !inAcceptance || i+1 == launchLine || strings.Contains(line, "`") {
			continue
		}
		out = append(out, commandsIn(strings.TrimPrefix(strings.TrimSpace(line), "- "))...)
	}
	return out
}

// commandsIn reads the go test commands of one span or line.
func commandsIn(s string) []goTest {
	var out []goTest
	words := strings.Fields(s)
	for i := 0; i+1 < len(words); i++ {
		if (words[i] != "go" && !strings.HasSuffix(words[i], "$(go")) || words[i+1] != "test" {
			continue
		}
		end := i + 2
		for end < len(words) && !endsCommand(words[end]) {
			end++
		}
		args := slices.Clone(words[i+2 : end])
		if end < len(words) && words[end] != ";" && strings.HasSuffix(words[end], ";") {
			args = append(args, strings.TrimSuffix(words[end], ";"))
		}
		if c, ok := parseGoTest(s, args); ok {
			out = append(out, c)
		}
		i = end
	}
	return out
}

// endsCommand reports whether a word ends a shell command: a separator, a pipe,
// a redirection or a word that ends in ";". The text of a word before its ";"
// still belongs to the command; commandsIn keeps it.
func endsCommand(w string) bool {
	switch w {
	case "&&", "||", "|", ";":
		return true
	}
	return strings.Contains(w, ">") || strings.HasSuffix(w, ";")
}

// parseGoTest reads the words after "go test": the -run value and the package
// arguments. No package argument is the root directory. A package argument
// that is not "." or a "./" path makes the command unreadable.
func parseGoTest(span string, words []string) (goTest, bool) {
	c := goTest{span: span}
	for j := 0; j < len(words); j++ {
		w := words[j]
		if !strings.HasPrefix(w, "-") {
			p, ok := parsePkg(w)
			if !ok {
				return goTest{}, false
			}
			c.pkgs = append(c.pkgs, p)
			continue
		}
		name, val, hasVal := strings.Cut(strings.TrimLeft(w, "-"), "=")
		if !hasVal && (name == "run" || valueFlags[name]) && j+1 < len(words) {
			j++
			val = words[j]
		}
		if name == "run" {
			c.run = runNames(val)
		}
	}
	if len(c.pkgs) == 0 {
		c.pkgs = []pkgArg{{}}
	}
	return c, true
}

// parsePkg reads one package argument: "." or a "./" path, cleaned, with an
// optional "/..." tree suffix. Closing quotes and parentheses around it are
// dropped. A path that leaves the repository is not read.
func parsePkg(w string) (pkgArg, bool) {
	w = strings.TrimRight(w, `)"'`)
	if w != "." && !strings.HasPrefix(w, "./") {
		return pkgArg{}, false
	}
	p := pkgArg{}
	if rest, ok := strings.CutSuffix(w, "/..."); ok {
		p.tree = true
		w = rest
	}
	c := path.Clean(w)
	if c == ".." || strings.HasPrefix(c, "../") {
		return pkgArg{}, false
	}
	if c != "." {
		p.dir = c
	}
	return p, true
}

// runNames reads the plain test names of a -run value: every "^", "$" and
// parenthesis is dropped, the quotes around what is left are trimmed, the rest
// is split at "|", a subtest part after "/" is dropped, and only plain names
// are kept. The parenthesis goes first because a "$(...)" substitution closes
// its quote with one: trimming quotes before it would leave a stray quote and
// lose the name.
func runNames(val string) []string {
	val = strings.Trim(strings.Map(func(r rune) rune {
		if strings.ContainsRune("^$()", r) {
			return -1
		}
		return r
	}, val), `'"`)
	var out []string
	for _, part := range strings.Split(val, "|") {
		part, _, _ = strings.Cut(part, "/")
		if isName(part) {
			out = append(out, part)
		}
	}
	return out
}

// isName reports whether s is one identifier: letters, digits and "_".
func isName(s string) bool {
	for _, c := range s {
		if c != '_' && (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return s != ""
}
