// Package permprompt reads the shell command of a Claude Code tool permission
// prompt from a pane screen. It reads from the bottom of the screen up and
// refuses anything that does not fit, so the caller gets a command only when
// every part of the prompt is there.
package permprompt

import (
	"fmt"
	"regexp"
	"strings"
)

// Prompt is the command and option numbers read from a permission prompt.
type Prompt struct {
	Command string
	Yes     int
	No      int
	Cursor  int
}

const (
	footerMark   = "esc to cancel"
	questionLine = "Do you want to proceed?"
	headerLine   = "Bash command"
	cursorMark   = "❯"
	pipeMark     = "│"
	dashMark     = "╌"
	solidMark    = "─"
)

var optionLine = regexp.MustCompile(`^(\d+)\.\s+(.+)$`)

type option struct {
	number int
	text   string
	cursor bool
}

// Read parses a Claude Code permission prompt from a pane screen. It reads
// from the bottom up: the footer, the numbered options, the question, the
// command frame and the header. Any screen that does not match the recorded
// layout returns an error naming the part that did not fit, and an empty
// Command.
func Read(screen string) (Prompt, error) {
	lines := strings.Split(screen, "\n")
	i := len(lines) - 1
	for i >= 0 && strings.TrimSpace(lines[i]) == "" {
		i--
	}
	if i < 0 || !strings.Contains(lines[i], footerMark) {
		return Prompt{}, fmt.Errorf("no footer with %q as the last non-empty line", footerMark)
	}
	i--

	for i >= 0 && strings.TrimSpace(lines[i]) == "" {
		i--
	}
	var opts []option
	for i >= 0 {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			break
		}
		opt, ok := parseOption(line)
		if !ok {
			break
		}
		opts = append(opts, opt)
		i--
	}
	if len(opts) == 0 {
		return Prompt{}, fmt.Errorf("no numbered options above the footer")
	}

	prompt := Prompt{Yes: 1}
	cursorCount, noCount := 0, 0
	for k, opt := range opts {
		want := len(opts) - k
		if opt.number != want {
			return Prompt{}, fmt.Errorf("gap in the option numbers: got %d, want %d", opt.number, want)
		}
		if opt.cursor {
			cursorCount++
			prompt.Cursor = opt.number
		}
		if k == len(opts)-1 && opt.text != "Yes" {
			return Prompt{}, fmt.Errorf("option 1 is %q, want %q", opt.text, "Yes")
		}
		if opt.text == "No" {
			noCount++
			prompt.No = opt.number
		}
	}
	if cursorCount != 1 {
		return Prompt{}, fmt.Errorf("%d cursors on the options, want 1", cursorCount)
	}
	if noCount != 1 {
		return Prompt{}, fmt.Errorf("%d options are %q, want 1", noCount, "No")
	}

	for i >= 0 && strings.TrimSpace(lines[i]) == "" {
		i--
	}
	if i < 0 || strings.TrimSpace(lines[i]) != questionLine {
		got := ""
		if i >= 0 {
			got = strings.TrimSpace(lines[i])
		}
		return Prompt{}, fmt.Errorf("missing the question %q above the options, got %q", questionLine, got)
	}
	i--

	for i >= 0 && strings.TrimSpace(lines[i]) == "" {
		i--
	}
	if i < 0 {
		return Prompt{}, fmt.Errorf("missing the lower dashed line above the question")
	}
	if !isDashed(lines[i]) {
		return Prompt{}, fmt.Errorf("line between the question and the lower dashed line: %q", strings.TrimSpace(lines[i]))
	}
	i--

	var rawCmd []string
	for i >= 0 && !isDashed(lines[i]) {
		rawCmd = append(rawCmd, lines[i])
		i--
	}
	if i < 0 {
		return Prompt{}, fmt.Errorf("missing the upper dashed line above the command")
	}
	if len(rawCmd) == 0 {
		return Prompt{}, fmt.Errorf("no command line between the dashed lines")
	}
	if len(rawCmd) != 1 {
		return Prompt{}, fmt.Errorf("%d command lines between the dashed lines, want 1: %s", len(rawCmd), quoteLines(rawCmd))
	}
	i--

	header := -1
	for i >= 0 {
		t := strings.TrimSpace(lines[i])
		if t == headerLine {
			header = i
			break
		}
		if isDashed(lines[i]) {
			return Prompt{}, fmt.Errorf("third dashed line between the solid line and the question: %q", t)
		}
		i--
	}
	if header < 0 {
		return Prompt{}, fmt.Errorf("missing the %q header line", headerLine)
	}
	if header == 0 || isDashed(lines[header-1]) || !isSolid(lines[header-1]) {
		return Prompt{}, fmt.Errorf("missing the solid header line directly above %q", headerLine)
	}

	cmd := strings.TrimSpace(rawCmd[0])
	if cmd == "" {
		return Prompt{}, fmt.Errorf("command line between the dashed lines is empty")
	}
	if strings.HasPrefix(cmd, pipeMark) {
		return Prompt{}, fmt.Errorf("command line starts with %q: %q", pipeMark, cmd)
	}
	prompt.Command = cmd
	return prompt, nil
}

func parseOption(line string) (option, bool) {
	var opt option
	if rest, ok := strings.CutPrefix(line, cursorMark); ok {
		opt.cursor = true
		line = strings.TrimSpace(rest)
	}
	m := optionLine.FindStringSubmatch(line)
	if m == nil {
		return option{}, false
	}
	n := 0
	for _, r := range m[1] {
		n = n*10 + int(r-'0')
	}
	opt.number = n
	opt.text = strings.TrimSpace(m[2])
	return opt, true
}

func isDashed(line string) bool { return ruleLine(line, dashMark) }
func isSolid(line string) bool  { return ruleLine(line, solidMark) }

func ruleLine(line, mark string) bool {
	t := strings.TrimSpace(line)
	if len([]rune(t)) < 10 {
		return false
	}
	return strings.Trim(t, mark) == ""
}

func quoteLines(lines []string) string {
	parts := make([]string, len(lines))
	for i, line := range lines {
		parts[i] = fmt.Sprintf("%q", strings.TrimSpace(line))
	}
	return strings.Join(parts, ", ")
}
