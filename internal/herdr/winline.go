package herdr

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"unicode"
)

// runForm selects the kind of line RunCommand types into a pane.
type runForm int

const (
	runFormPOSIX runForm = iota
	runFormWindows
)

// systemRunForm returns the form New uses on this system.
func systemRunForm() runForm {
	if runtime.GOOS == "windows" {
		return runFormWindows
	}
	return runFormPOSIX
}

const (
	// maxWindowsCommand is the most UTF-16 units of the program and its
	// arguments RunCommand accepts on Windows. The system limit is 32767;
	// the rest leaves room for the resolved program path and a launcher
	// prefix.
	maxWindowsCommand = 32000
	// windowsScriptPattern names the launcher script file. It holds no agent
	// name.
	windowsScriptPattern = "run-*.ps1"
	// windowsLauncher is the part of the typed line before the quoted script
	// path.
	windowsLauncher = "powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "
	// windowsCmdRefusedMessage is the one line the script prints before it
	// ends, when the program is a .cmd or .bat file and an argument holds a
	// newline or a double quote.
	windowsCmdRefusedMessage = "anjir2: cannot start a .cmd or .bat program with an argument that holds a newline or a double quote; not starting it"
)

type winEnv struct {
	key, value string
}

// runCommandWindows writes a PowerShell script and types the launcher line
// that Windows PowerShell, PowerShell 7 and cmd all read alike.
func (c *Client) runCommandWindows(ctx context.Context, pane string, argv []string) error {
	env, program, args, positions, err := parseWindowsArgv(argv)
	if err != nil {
		return fmt.Errorf("pane run: %w", err)
	}
	script, units, err := buildWindowsScript(program, args, positions, env)
	if err != nil {
		return fmt.Errorf("pane run: %w", err)
	}
	if units > maxWindowsCommand {
		return fmt.Errorf("pane run: command line is %d UTF-16 units, over the %d limit", units, maxWindowsCommand)
	}
	path, err := writePrivateFile(windowsScriptPattern, "\ufeff"+script, "script")
	if err != nil {
		return fmt.Errorf("pane run: %w", err)
	}
	if err := checkWindowsScriptPath(path); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("pane run: %w", err)
	}
	if _, err := c.r.Run(ctx, "pane", "run", pane, windowsLauncher+`"`+path+`"`); err != nil {
		return fmt.Errorf("pane run: %w", err)
	}
	return nil
}

// parseWindowsArgv splits a leading env and its K=V words from the program.
// positions are the indices of the arguments in argv, so a refusal can name
// the argument the caller gave.
func parseWindowsArgv(argv []string) (env []winEnv, program string, args []string, positions []int, err error) {
	i := 0
	if argv[0] == "env" {
		i = 1
		for i < len(argv) && strings.Contains(argv[i], "=") {
			key, value, _ := strings.Cut(argv[i], "=")
			env = append(env, winEnv{key: key, value: value})
			i++
		}
	}
	if i >= len(argv) {
		return nil, "", nil, nil, fmt.Errorf("env has no program")
	}
	program = argv[i]
	i++
	for ; i < len(argv); i++ {
		args = append(args, argv[i])
		positions = append(positions, i)
	}
	return env, program, args, positions, nil
}

// buildWindowsScript returns the script text, without the byte order mark,
// and the UTF-16 units of the program and its escaped arguments with their
// quotes and spaces. It changes no caller data.
func buildWindowsScript(program string, args []string, positions []int, env []winEnv) (string, int, error) {
	values := make([]string, len(args))
	needsCmdCheck := false
	for i, arg := range args {
		if strings.ContainsAny(arg, "\n\r\"") {
			needsCmdCheck = true
		}
		if arg == "" {
			values[i] = `""`
			continue
		}
		e := windowsEscapeQuotes(arg)
		switch {
		case ps51AddsQuotes(e):
			values[i] = doubleTrailingBackslashes(e)
		case strings.ContainsAny(e, " \t"):
			return "", 0, fmt.Errorf("argument at argv[%d] %q holds a space or a tab after an odd number of double quotes, which Windows PowerShell 5.1 cannot pass", positions[i], arg)
		default:
			values[i] = e
		}
	}
	units := windowsCommandUnits(program, values)
	var b strings.Builder
	b.WriteString(windowsEnvLines(env))
	if needsCmdCheck {
		b.WriteString(windowsCmdCheck(program))
	}
	b.WriteString(windowsInvocation(program, values))
	return b.String(), units, nil
}

// windowsEscapeQuotes applies the Windows command line rule to one argument:
// backslashes before a double quote are doubled and the quote becomes \".
func windowsEscapeQuotes(s string) string {
	var b strings.Builder
	backslashes := 0
	for _, r := range s {
		switch r {
		case '\\':
			backslashes++
		case '"':
			b.WriteString(strings.Repeat(`\\`, backslashes))
			b.WriteString(`\"`)
			backslashes = 0
		default:
			b.WriteString(strings.Repeat(`\`, backslashes))
			b.WriteRune(r)
			backslashes = 0
		}
	}
	b.WriteString(strings.Repeat(`\`, backslashes))
	return b.String()
}

// ps51AddsQuotes reports whether Windows PowerShell 5.1 will put quotes around
// the escaped argument e: it does when a whitespace character follows an even
// number of double quotes.
func ps51AddsQuotes(e string) bool {
	quotes := 0
	for _, r := range e {
		switch {
		case r == '"':
			quotes++
		case unicode.IsSpace(r) && quotes%2 == 0:
			return true
		}
	}
	return false
}

// doubleTrailingBackslashes doubles the backslashes at the end of e, because
// Windows PowerShell 5.1 does not, and its closing quote would escape the last
// one.
func doubleTrailingBackslashes(e string) string {
	n := 0
	for i := len(e) - 1; i >= 0 && e[i] == '\\'; i-- {
		n++
	}
	if n == 0 {
		return e
	}
	return e + strings.Repeat(`\`, n)
}

// psSingleQuoted quotes s as one PowerShell single-quoted string. The four
// typographic single quotes are doubled as well, because the PowerShell
// parser reads them like an apostrophe.
func psSingleQuoted(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		if isPSSingleQuote(r) {
			b.WriteRune(r)
		}
		b.WriteRune(r)
	}
	b.WriteByte('\'')
	return b.String()
}

func isPSSingleQuote(r rune) bool {
	switch r {
	case '\'', '\u2018', '\u2019', '\u201a', '\u201b':
		return true
	}
	return false
}

// windowsEnvLines turns the leading env words into $env:K = 'V' lines. A
// TMPDIR also sets TMP and TEMP, the variables Windows programs read.
func windowsEnvLines(env []winEnv) string {
	var b strings.Builder
	for _, e := range env {
		fmt.Fprintf(&b, "$env:%s = %s\n", e.key, psSingleQuoted(e.value))
		if strings.EqualFold(e.key, "TMPDIR") {
			fmt.Fprintf(&b, "$env:TMP = %s\n", psSingleQuoted(e.value))
			fmt.Fprintf(&b, "$env:TEMP = %s\n", psSingleQuoted(e.value))
		}
	}
	return b.String()
}

// windowsCmdCheck is the guard a script starts with when an argument holds a
// newline or a double quote: a .cmd or .bat program loses everything after a
// newline, so it must not start with half a prompt.
func windowsCmdCheck(program string) string {
	return fmt.Sprintf("$target = Get-Command ([WildcardPattern]::Escape(%s)) -ErrorAction SilentlyContinue | Select-Object -First 1\n"+
		"if ($target -and ($target.Source -match '\\.(cmd|bat)$')) {\n"+
		"    Write-Output %s\n"+
		"    exit 1\n"+
		"}\n", psSingleQuoted(program), psSingleQuoted(windowsCmdRefusedMessage))
}

// windowsInvocation returns the line that runs the program with its prepared
// argument values.
func windowsInvocation(program string, values []string) string {
	var b strings.Builder
	b.WriteString("& ")
	b.WriteString(psSingleQuoted(program))
	for _, v := range values {
		b.WriteByte(' ')
		b.WriteString(psSingleQuoted(v))
	}
	b.WriteByte('\n')
	return b.String()
}

// windowsCommandUnits counts the UTF-16 units of the program and its escaped
// arguments, plus a quote pair around each and a space between them.
func windowsCommandUnits(program string, values []string) int {
	units := utf16Units(program) + 2
	for _, v := range values {
		units += 1 + 2 + utf16Units(v)
	}
	return units
}

func utf16Units(s string) int {
	n := 0
	for _, r := range s {
		if r > 0xffff {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// checkWindowsScriptPath refuses a script path that the three shells read
// differently inside the launcher's double quotes: PowerShell expands $ and
// a backtick, cmd expands %, and the typographic quotes are read as quotes.
func checkWindowsScriptPath(path string) error {
	for _, r := range path {
		switch r {
		case '$', '`', '%', '"', '\u201c', '\u201d', '\u201e':
			return fmt.Errorf("script path %s holds %q, which the shells read differently", path, r)
		}
	}
	return nil
}
