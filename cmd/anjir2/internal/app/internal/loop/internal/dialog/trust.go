package dialog

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/decide"
)

// The trust screen of Claude Code 2.1.355 and 2.1.356. In a linked worktree it
// asks about the main checkout and names the worktree on the next line.
// Exact texts, case-sensitive.
const (
	trustFolder     = "Trust this folder?"
	trustRepository = "Trust this repository?"
	trustOpenedFrom = "Opened from "
	trustNo         = "No, exit"
	trustYesFolder  = "Yes, I trust this folder"
	trustYesRepo    = "Yes, I trust this repository"
	trustExplain    = "Files here can run code without asking"
	trustFooter     = "enter to confirm"
	menuCursor      = "❯"
)

// FromRunTail builds the question a blocked run pane shows: the trust screen
// TrustMenu accepts, else FromTail's question. A folder-trust question is a
// plain choice, which gets no key, when the tail shows a part of the trust menu
// TrustMenu refused, or a menu cursor that does not stand on a yes. This reads
// the whole tail, since a question's text is cut.
func FromRunTail(tail, repo, worktree string) *decide.Question {
	if q := TrustMenu(tail, repo, worktree); q != nil {
		return q
	}
	q := FromTail(tail, worktree)
	if q.Kind == "folder-trust" && (hasTrustScreen(tail) || !cursorAllowsEnter(tail, q.Path)) {
		q.Kind, q.Path, q.Worktree = "choice", "", ""
	}
	return q
}

// hasTrustScreen reports whether a line of the tail is a trust question, an
// option or the footer of the trust menu, whatever the other lines say.
func hasTrustScreen(tail string) bool {
	for line := range strings.SplitSeq(tail, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), menuCursor))
		switch line {
		case trustFolder, trustRepository, trustNo, trustYesFolder, trustYesRepo:
			return true
		}
		if strings.HasPrefix(line, trustFooter) {
			return true
		}
	}
	return false
}

// cursorAllowsEnter reports whether the last menu cursor below the path stands
// on a yes, numbered or not. A screen with no such cursor is allowed. A cursor
// sign above the path is a shell prompt.
func cursorAllowsEnter(tail, path string) bool {
	if _, below, ok := strings.Cut(tail, path); ok {
		tail = below
	}
	allowed := true
	for line := range strings.SplitSeq(tail, "\n") {
		if option, ok := strings.CutPrefix(strings.TrimSpace(line), menuCursor); ok {
			option = strings.TrimLeft(strings.TrimSpace(option), "0123456789.) ")
			allowed = isYesAnswer(option)
		}
	}
	return allowed
}

// isYesAnswer reports whether a menu option is a yes answer, not a word that
// merely starts with "yes".
func isYesAnswer(option string) bool {
	rest, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(option)), "yes")
	if !ok {
		return false
	}
	if rest == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

// TrustMenu reads Claude Code's trust screen from a pane tail. It returns a
// folder-trust question only when the last such screen names exactly the run's
// own worktree, or the repository's main checkout opened from that worktree,
// and offers "No, exit" above "Yes, I trust this ...", with the cursor on one of
// them and the footer below. Anything else, a wrapped path included, returns nil.
func TrustMenu(tail, repo, worktree string) *decide.Question {
	if !filepath.IsAbs(repo) || !filepath.IsAbs(worktree) {
		return nil
	}
	repo, worktree = filepath.Clean(repo), filepath.Clean(worktree)
	var lines []string
	for line := range strings.SplitSeq(tail, "\n") {
		line = strings.TrimLeft(line, " \t")
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	start := -1
	for i, line := range lines {
		if line == trustFolder || line == trustRepository {
			start = i
		}
	}
	if start < 0 {
		return nil
	}
	want := []string{worktree}
	yesLabel := trustYesFolder
	if lines[start] == trustRepository {
		want = []string{repo, trustOpenedFrom + worktree}
		yesLabel = trustYesRepo
	}
	rest := lines[start+1:]
	// After the heading: the paths, one explanation line, the two options, and the footer.
	if len(rest) != len(want)+4 {
		return nil
	}
	for i, w := range want {
		if rest[i] != w {
			return nil
		}
	}
	if !strings.HasPrefix(strings.TrimSpace(rest[len(want)]), trustExplain) {
		return nil
	}
	no, yes, ok := trustOptions(rest[len(want)+1], rest[len(want)+2], yesLabel)
	if !ok || no == yes || !strings.HasPrefix(rest[len(want)+3], trustFooter) {
		return nil
	}
	return &decide.Question{
		Kind:     "folder-trust",
		Text:     trustText(lines[start:]),
		Path:     worktree,
		Worktree: worktree,
	}
}

// trustText builds the dialog text from the screen's lines, keeping the last
// lines within dialogTextRunes runes. Each run of spaces becomes one space and
// each line is cut, so the cursor, the options and the footer always fit.
func trustText(lines []string) string {
	const lineRunes = dialogTextRunes / 4
	cut := make([]string, len(lines))
	for i, line := range lines {
		r := []rune(strings.Join(strings.Fields(line), " "))
		if len(r) > lineRunes {
			r = r[:lineRunes]
		}
		cut[i] = string(r)
	}
	return LastLines(strings.Join(cut, "\n"), dialogTextRunes)
}

// TrustKey returns the next key for a trust menu: "down"
// while the cursor stands on "No, exit" right above the yes, "Enter" once it
// stands on the yes. It reports false for any other text.
func TrustKey(text string) (string, bool) {
	lines := strings.Split(text, "\n")
	yesLabel := trustYesIn(lines)
	for i := len(lines) - 2; i >= 0; i-- {
		if no, yes, ok := trustOptions(lines[i], lines[i+1], yesLabel); ok {
			switch {
			case no && !yes:
				return "down", true
			case yes && !no:
				return "Enter", true
			}
			return "", false
		}
	}
	return "", false
}

// trustYesIn returns the yes label of the heading the text shows, or "" when
// the heading is not in the text.
func trustYesIn(lines []string) string {
	label := ""
	for _, line := range lines {
		switch strings.TrimSpace(line) {
		case trustFolder:
			label = trustYesFolder
		case trustRepository:
			label = trustYesRepo
		}
	}
	return label
}

// trustOptions reads the two option lines of the trust menu and reports which
// of them carry the cursor. When yesLabel is not empty, the yes option must
// have that label.
func trustOptions(first, second, yesLabel string) (no, yes, ok bool) {
	a, no := strings.CutPrefix(strings.TrimSpace(first), menuCursor)
	b, yes := strings.CutPrefix(strings.TrimSpace(second), menuCursor)
	b = strings.TrimSpace(b)
	if yesLabel == "" {
		ok = b == trustYesFolder || b == trustYesRepo
	} else {
		ok = b == yesLabel
	}
	return no, yes, strings.TrimSpace(a) == trustNo && ok
}
