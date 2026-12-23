package dialog

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/mfh7/anjir/v2/internal/decide"
	"github.com/mfh7/anjir/v2/internal/permprompt"
)

// dialogTextRunes bounds the dialog text taken from the tail.
const dialogTextRunes = 400

// numberedOption matches a numbered option line such as "1. yes" or "2) no".
var numberedOption = regexp.MustCompile(`^\s*(\d+)[.)]\s+(.+?)\s*$`)

// numberedOptions parses the numbered options of a dialog tail. It returns
// them only when they are clearly options: at least two, numbered 1, 2, ... in
// order.
func numberedOptions(text string) []string {
	var opts []string
	want := 1
	for _, line := range strings.Split(text, "\n") {
		m := numberedOption.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n != want {
			continue
		}
		opts = append(opts, m[2])
		want++
	}
	if len(opts) < 2 {
		return nil
	}
	return opts
}

// quoteChars are the characters that may quote a path in a dialog tail.
const quoteChars = "\"'`"

// isPathStart reports whether b may sit just before an absolute path.
func isPathStart(b byte) bool {
	switch b {
	case ' ', '\t', '\r', '\n', '(', '"', '\'', '`':
		return true
	}
	return false
}

// isPathStop reports whether b ends an unquoted path token.
func isPathStop(b byte) bool {
	switch b {
	case ' ', '\t', '\r', '\n', '"', '\'', '`', '(', ')', '[', ']':
		return true
	}
	return false
}

// allowedAfterPath reports whether r may follow a path on its line:
// punctuation or whitespace. Anything else, including a quote, is an extra
// word or an unbalanced quote.
func allowedAfterPath(r rune) bool {
	switch r {
	case '.', ',', ';', ':', '?', '!', ')', ']', ' ', '\t', '\r':
		return true
	}
	return false
}

// balancedQuotes reports whether every quote character on the line is paired.
// A stray quote is not harmless suffix punctuation: it makes the path
// ambiguous, so the caller fails closed.
func balancedQuotes(line string) bool {
	for _, q := range quoteChars {
		if strings.Count(line, string(q))%2 != 0 {
			return false
		}
	}
	return true
}

// dialogPath returns the single absolute path a dialog tail names, when the
// rest of that path's line is empty or only punctuation and whitespace. A
// quoted path (double, single or backtick) is read up to its closing quote,
// spaces included; an unquoted path ends at the first whitespace. An
// unbalanced quote, no path, two paths or extra words after the path all
// report false, so the caller fails closed.
func dialogPath(text string) (string, bool) {
	var found []string
	clean := true
	for i := 0; i < len(text); i++ {
		if text[i] != '/' {
			continue
		}
		if i > 0 && !isPathStart(text[i-1]) {
			continue
		}

		lineStart := strings.LastIndexByte(text[:i], '\n') + 1
		lineEnd := len(text)
		if k := strings.IndexByte(text[i:], '\n'); k >= 0 {
			lineEnd = i + k
		}
		if !balancedQuotes(text[lineStart:lineEnd]) {
			return "", false
		}

		var path, rest string
		if i > 0 && strings.ContainsRune(quoteChars, rune(text[i-1])) {
			q := text[i-1]
			end := strings.IndexByte(text[i:], q)
			if end < 0 {
				// An unbalanced quote: fail closed.
				return "", false
			}
			path = text[i : i+end]
			rest = text[i+end+1:] // after the closing quote
		} else {
			j := i
			for j < len(text) && !isPathStop(text[j]) {
				j++
			}
			path = strings.TrimRight(text[i:j], ".,;:!?")
			rest = text[i+len(path):]
		}

		if k := strings.IndexByte(rest, '\n'); k >= 0 {
			rest = rest[:k]
		}
		for _, r := range rest {
			if !allowedAfterPath(r) {
				clean = false
			}
		}
		found = append(found, filepath.Clean(path))
	}
	if len(found) != 1 || !clean {
		return "", false
	}
	return found[0], true
}

// permissionPrompt is the line Claude Code shows under a tool permission
// prompt. Exact text, case-sensitive.
const permissionPrompt = "Do you want to proceed?"

// FromTail builds the question a blocked pane shows. A tail with the
// tool permission prompt is the permission question: the harness answers it
// itself or the user does, never the watchdog. A tail that asks about trust
// and names exactly one path equal to the run's worktree is the folder-trust
// question; everything else, including a missing path, several paths, a
// subdirectory, a path outside the worktree or extra words after the path, is
// a plain choice. Reversible stays false: only a later rule may turn it on.
func FromTail(tail, worktree string) *decide.Question {
	q := &decide.Question{
		Kind:       "choice",
		Text:       LastLines(tail, dialogTextRunes),
		Options:    numberedOptions(tail),
		Reversible: false,
	}
	if strings.Contains(tail, permissionPrompt) {
		q.Kind = "permission"
		if p, err := permprompt.Read(tail); err == nil {
			q.Command = p.Command
		}
		return q
	}
	if !strings.Contains(strings.ToLower(tail), "trust") {
		return q
	}
	path, ok := dialogPath(tail)
	if !ok || worktree == "" {
		return q
	}
	wt := filepath.Clean(worktree)
	if !filepath.IsAbs(wt) || path != wt {
		return q
	}
	q.Kind = "folder-trust"
	q.Path = path
	q.Worktree = wt
	return q
}

// LastLines returns the last non-empty lines of text, at most maxRunes runes,
// keeping their order. A single line longer than maxRunes keeps its tail.
func LastLines(text string, maxRunes int) string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return ""
	}
	out := lines[len(lines)-1]
	for i := len(lines) - 2; i >= 0; i-- {
		cand := lines[i] + "\n" + out
		if len([]rune(cand)) > maxRunes {
			break
		}
		out = cand
	}
	if r := []rune(out); len(r) > maxRunes {
		out = string(r[len(r)-maxRunes:])
	}
	return out
}
