package briefcheck

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// sharedTmp matches a whole path token that is a shared temp folder, /tmp,
// /var/tmp or their /private forms on macOS, or a path under one.
var sharedTmp = regexp.MustCompile(`^(?:/private)?(?:/var)?/tmp(?:/.*)?$`)

// tokenSeparators end a path token besides white space: quotes, a backtick,
// the shell's separators and redirections, and the = , : [ ] of options,
// lists and links. A brace is no separator, so ${TMPDIR}/tmp stays one token.
const tokenSeparators = "\"'`;|&()<>=,:[]"

// tmpTokens returns the path tokens of line that name a shared temp folder,
// each without a trailing . , ! or ? of the sentence around it.
func tmpTokens(line string) []string {
	var out []string
	for _, tok := range strings.FieldsFunc(line, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(tokenSeparators, r)
	}) {
		if t := strings.TrimRight(tok, ".,!?"); sharedTmp.MatchString(t) {
			out = append(out, t)
		}
	}
	return out
}

// TmpLines checks a brief for a shared temp path. Every agent of a flow keeps
// its files in its task's scratch folder, its TMPDIR; a command on a shared
// path can meet another task's file. Every line is read, prose included,
// except two: the lines of the first closed ```diff block, the block every
// brief's extraction command takes, and the anjir2 run line, the manager's
// command, whose task file may sit under /tmp on Linux. Telling commands from
// prose is left out on purpose: a brief names the folder in words or as
// "$TMPDIR" instead.
func TmpLines(lines []string) []Line {
	from, to := diffBlock(lines)
	var out []Line
	for i, raw := range lines {
		if i >= from && i <= to {
			continue
		}
		if _, ok := launchText(strings.TrimSuffix(raw, "\r")); ok {
			continue
		}
		if toks := tmpTokens(raw); len(toks) > 0 {
			out = append(out, Line{Tag: tagFail, Text: fmt.Sprintf(
				"tmp: line %d names the shared path %s; a brief names it in words or uses \"$TMPDIR\", the task's scratch folder", i+1, toks[0])})
		}
	}
	if len(out) == 0 {
		return []Line{{Tag: tagOK, Text: "tmp: no line names a shared temp path"}}
	}
	return out
}

// diffBlock returns the line indexes of the first line exactly ```diff and of
// the next line exactly ```, as the brief's extraction command and DiffBlock
// (diffblock.go) find them: a CRLF fence is no fence there, so it is none here.
// A block that never closes is no block: from is past every line.
func diffBlock(lines []string) (from, to int) {
	from = -1
	for i, line := range lines {
		switch {
		case from < 0 && line == "```diff":
			from = i
		case from >= 0 && line == "```":
			return from, i
		}
	}
	return len(lines), len(lines)
}
