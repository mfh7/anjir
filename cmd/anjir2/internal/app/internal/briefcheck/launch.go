package briefcheck

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Launch is what a brief's one `anjir2 run` line says.
type Launch struct {
	// Line is the 1-based line number of the launch line in the brief.
	Line          int
	Scope         []string
	New           []string
	RequiredTests []string
	Decision      string
	// Seat is the --seat value, empty when the line names none.
	Seat string
	// Tier is the tier run resolves from --tier and --facts; TierForced is
	// true when the line names --tier.
	Tier       string
	TierForced bool
	// Task is the task argument run's parser reads. The one shell form the
	// check allows, "$(cat <path>)", passes only as this word, and only once.
	Task string
}

// Parser parses the words after "anjir2 run" the way `anjir2 run` parses them,
// and returns every error run would refuse the line for.
type Parser func(args []string) (Launch, []error)

// decisionName is what a --decision value looks like. Anything else is the
// brief template's placeholder.
var decisionName = regexp.MustCompile(`^D-\d+$`)

// errOpenQuote is the splitter's refusal of a quote that never closes.
var errOpenQuote = errors.New("has an unclosed quote")

// FlagError marks the error of a run flag that did not parse. On such a line
// run's parser reads no task, so the first whole-word cat form is left to the
// flag finding (D-755); its text stays the flag package's own.
type FlagError struct{ Err error }

// Error returns the flag package's text.
func (e FlagError) Error() string { return e.Err.Error() }

// flagStopped reports whether the parse of a launch line stopped on a flag.
func flagStopped(errs []error) bool {
	for _, err := range errs {
		var fe FlagError
		if errors.As(err, &fe) {
			return true
		}
	}
	return false
}

// checkLaunch finds the brief's one `anjir2 run` line and checks its shape: no
// shell expansion, one task word, a real decision, a scope. No line or several
// leave nothing to read, so the flag checks do not run.
func checkLaunch(lines []string, parse Parser) []Line {
	out, _, _ := readLaunch(lines, parse)
	return out
}

// readLaunch is checkLaunch with the launch the line names and ok, which is
// true only when the brief holds exactly one launch line, the splitter read it
// and run's parser returned no error: then the checks that read the repository
// have flags to work with.
func readLaunch(lines []string, parse Parser) ([]Line, Launch, bool) {
	var numbers []int
	var texts []string
	for i, line := range lines {
		if t, ok := launchText(line); ok {
			numbers = append(numbers, i+1)
			texts = append(texts, t)
		}
	}
	switch len(numbers) {
	case 0:
		return []Line{{Tag: tagFail, Text: "launch: no anjir2 run line"}}, Launch{}, false
	case 1:
	default:
		at := make([]string, len(numbers))
		for i, n := range numbers {
			at[i] = strconv.Itoa(n)
		}
		return []Line{{Tag: tagFail, Text: fmt.Sprintf(
			"launch: %d anjir2 run lines (lines %s); check the part's own task file",
			len(numbers), strings.Join(at, ", "))}}, Launch{}, false
	}
	num, text := numbers[0], texts[0]
	words, err := splitWords(strings.TrimPrefix(text, "anjir2 run "))
	var l Launch
	var errs []error
	if err == nil {
		l, errs = parse(words)
	}
	l.Line = num
	var out []Line
	for _, e := range expansions(text, l.Task, flagStopped(errs)) {
		out = append(out, Line{Tag: tagFail, Text: fmt.Sprintf(
			"launch: line %d uses a shell expansion %s; write the values literally", num, e)})
	}
	if path, ok := catPath(text, l.Task); ok {
		if _, err := os.Stat(path); err != nil {
			out = append(out, Line{Tag: tagWarn, Text: fmt.Sprintf(
				"launch: the task file %s does not exist yet", path)})
		}
	} else if hasSections(lines) && l.Task != "" {
		out = append(out, Line{Tag: tagFail, Text: fmt.Sprintf(
			"launch: line %d passes only the title %q, not the brief file; use \"$(cat <brief file>)\" as the task: a launch that passes only a title carries no brief to the writer",
			num, l.Task)})
	}
	if err != nil {
		out = append(out, Line{Tag: tagFail, Text: fmt.Sprintf("launch: line %d %s", num, err)})
	}
	for _, err := range errs {
		out = append(out, Line{Tag: tagFail, Text: err.Error()})
	}
	if l.Decision != "" && !decisionName.MatchString(l.Decision) {
		out = append(out, Line{Tag: tagFail, Text: fmt.Sprintf(
			"launch: --decision %s is a placeholder", l.Decision)})
	}
	if err == nil && len(errs) == 0 && len(l.Scope) == 0 {
		out = append(out, Line{Tag: tagWarn, Text: "launch: no --scope: the run has no path limit"})
	}
	return out, l, err == nil && len(errs) == 0
}

// launchText returns the text of a line that reads as a launch line, with the
// bullet, the shell prompt and the backticks or fence around it taken off.
func launchText(line string) (string, bool) {
	s := strings.TrimSpace(line)
	for {
		before := s
		if t, ok := strings.CutPrefix(s, "- "); ok {
			s = strings.TrimSpace(t)
		} else if t, ok := strings.CutPrefix(s, "$ "); ok {
			s = strings.TrimSpace(t)
		}
		s = trimWrap(s)
		if s == before {
			break
		}
	}
	if !strings.HasPrefix(s, "anjir2 run ") {
		return "", false
	}
	return s, true
}

// trimWrap takes a code fence or a pair of backticks off s.
func trimWrap(s string) string {
	if strings.HasPrefix(s, "```") && strings.HasSuffix(s, "```") && len(s) > 6 {
		return strings.TrimSpace(s[3 : len(s)-3])
	}
	if strings.HasPrefix(s, "`") && strings.HasSuffix(s, "`") && len(s) > 2 {
		return strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

// expansions lists the shell forms a launch line may not hold. The one form it
// may hold is the task argument "$(cat <path>)", the task read from a file, and
// only once: task is the task word run's parser reads, so the first form passes
// only as that whole word. Every further form is a finding wherever it sits,
// because run takes one task. A line whose flags stopped at a flag has no task
// to compare with, so its first whole-word form is left to the flag finding
// (D-755): that is the one case where the form passes without a task.
func expansions(line, task string, flagsStopped bool) []string {
	forms := catForms(line)
	skip, stop := -1, -1 // the allowed form's $, and the index after its close quote
	if len(forms) > 0 && forms[0].whole && (flagsStopped || forms[0].word == task) {
		skip = forms[0].at
		stop = forms[0].at + len(forms[0].word) + 1
	}
	var out []string
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '`':
			out = append(out, "`")
		case '$':
			if i == skip {
				i = stop - 1
				continue
			}
			out = append(out, expansionText(line[i:]))
		}
	}
	return out
}

// expansionText is the expansion that starts s: $NAME, ${NAME} or $(command).
func expansionText(s string) string {
	if len(s) < 2 {
		return s
	}
	switch s[1] {
	case '{':
		if end := strings.IndexByte(s, '}'); end > 0 {
			return s[:end+1]
		}
	case '(':
		if end := strings.IndexByte(s, ')'); end > 0 {
			return s[:end+1]
		}
	default:
		end := 1
		for end < len(s) && nameByte(s[end]) {
			end++
		}
		return s[:end]
	}
	return s
}

// nameByte reports whether c may sit in a shell name.
func nameByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// catForm is one "$(cat <path>)" form of a launch line.
type catForm struct {
	// at is the index of the $ in the line.
	at int
	// path is the path the form names.
	path string
	// word is the unquoted word the form is, "$(cat <path>)".
	word string
	// whole reports whether the form is a quoted word of its own, so it can be
	// the task argument.
	whole bool
}

// catForms lists the cat forms of a line, in order. It finds a form whether or
// not it is a whole word, so a line with two of them counts both.
func catForms(line string) []catForm {
	var out []catForm
	for at := 0; at < len(line); at++ {
		if line[at] != '$' {
			continue
		}
		rest, ok := strings.CutPrefix(line[at:], "$(cat ")
		if !ok {
			continue
		}
		end := strings.IndexByte(rest, ')')
		if end <= 0 {
			continue
		}
		path := rest[:end]
		f := catForm{at: at, path: path, word: "$(cat " + path + ")"}
		f.whole = wholeWordForm(line, f.at, len(f.word), path)
		out = append(out, f)
	}
	return out
}

// wholeWordForm reports whether the form at at, whose word is n bytes long, is
// a quoted word of its own: its opening quote opens the line or follows a
// space, its closing quote ends the line or precedes a space, and its path
// holds no space, quote, backtick, $ or parenthesis. A flag value or a word
// with more text around it is not that form.
func wholeWordForm(line string, at, n int, path string) bool {
	if at == 0 || line[at-1] != '"' || at >= 2 && !spaceByte(line[at-2]) {
		return false
	}
	if strings.ContainsAny(path, " \t\"'`$()") {
		return false
	}
	after := at + n
	if !strings.HasPrefix(line[after:], `"`) {
		return false
	}
	return after+1 >= len(line) || spaceByte(line[after+1])
}

// spaceByte reports whether c separates two words.
func spaceByte(c byte) bool { return c == ' ' || c == '\t' }

// hasSections reports whether the brief holds a section heading: a line
// starting with "## " outside fenced blocks, as checkContract reads them. A
// brief with no section is a light-path task and keeps the old check, which
// asks nothing of its task word.
func hasSections(lines []string) bool {
	var f fence
	for _, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		if f.step(line) {
			continue
		}
		if f.open {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			return true
		}
	}
	return false
}

// catPath returns the path of the line's task word, when the line's first cat
// form is that whole word and names the task run's parser reads. A line with no
// task has no task file to warn about.
func catPath(line, task string) (string, bool) {
	forms := catForms(line)
	if len(forms) == 0 || !forms[0].whole || task == "" || forms[0].word != task {
		return "", false
	}
	return forms[0].path, true
}

// splitWords splits a launch line's arguments on spaces, reading single
// quotes, double quotes and backslash. Inside double quotes a backslash
// escapes the next byte, so an escaped quote stays in the word; inside single
// quotes it is a plain byte. Nothing is expanded or globbed.
func splitWords(s string) ([]string, error) {
	var words []string
	var cur strings.Builder
	started := false
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
				continue
			}
			cur.WriteByte(c)
		case quote == '"':
			switch {
			case c == '"':
				quote = 0
			case c == '\\' && i+1 < len(s):
				i++
				cur.WriteByte(s[i])
			default:
				cur.WriteByte(c)
			}
		case c == ' ' || c == '\t':
			if started {
				words = append(words, cur.String())
				cur.Reset()
				started = false
			}
		case c == '\'' || c == '"':
			quote = c
			started = true
		case c == '\\' && i+1 < len(s):
			i++
			cur.WriteByte(s[i])
			started = true
		default:
			cur.WriteByte(c)
			started = true
		}
	}
	if quote != 0 {
		return nil, errOpenQuote
	}
	if started {
		words = append(words, cur.String())
	}
	return words, nil
}
