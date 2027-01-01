// Package cmdline splits a process command line into words and gives a
// program's name the way each system reads them. It imports the standard
// library only, so both readings build and test on every system.
package cmdline

import (
	"errors"
	"path"
	"runtime"
	"strings"
)

// Reading names the command-line rules of one system. The zero value is Unix.
type Reading int

const (
	// Unix splits on any whitespace and takes the name after the last slash.
	Unix Reading = iota
	// Windows follows CommandLineToArgvW and strips one trailing .exe.
	Windows
)

// System returns the reading of the running system. It is the only place in
// this package that looks at the system.
func System() Reading {
	if runtime.GOOS == "windows" {
		return Windows
	}
	return Unix
}

// Words splits line into words with the reading's rules. The Unix reading is
// strings.Fields and never fails. The Windows reading follows
// CommandLineToArgvW: only space and tab separate words, the first word has
// its own quoting rule, and backslashes before a quote follow the 2n/2n+1
// rule. A doubtful line gives no words and an error.
func Words(r Reading, line string) ([]string, error) {
	if r == Windows {
		return windowsWords(line)
	}
	return strings.Fields(line), nil
}

// ProgramName returns the name of a program path with the reading's rules.
// Unix takes path.Base. Windows takes the base after the last backslash or
// slash, lowers it and removes one trailing .exe.
func ProgramName(r Reading, p string) string {
	if r == Windows {
		return windowsName(p)
	}
	return path.Base(p)
}

var (
	errUnterminated = errors.New("cmdline: unterminated quote")
	errQuoteQuote   = errors.New("cmdline: closing quote followed at once by a quote")
	errFirstQuote   = errors.New("cmdline: first word closing quote is not followed by space, tab or the end")
)

// windowsWords parses line with the CommandLineToArgvW rules.
func windowsWords(line string) ([]string, error) {
	var words []string
	first := true
	for i := 0; i < len(line); {
		for i < len(line) && isSeparator(line[i]) {
			i++
		}
		if i >= len(line) {
			break
		}
		var (
			word string
			next int
			err  error
		)
		if first {
			word, next, err = firstWord(line, i)
			first = false
		} else {
			word, next, err = nextWord(line, i)
		}
		if err != nil {
			return nil, err
		}
		words = append(words, word)
		i = next
	}
	return words, nil
}

// isSeparator reports whether c separates Windows words.
func isSeparator(c byte) bool {
	return c == ' ' || c == '\t'
}

// firstWord reads the first word at start. A quoted first word runs to the
// next quote, with backslashes literal, and its closing quote must be followed
// by a separator or the end. An unquoted first word runs to a separator.
func firstWord(line string, start int) (string, int, error) {
	if line[start] == '"' {
		j := strings.IndexByte(line[start+1:], '"')
		if j < 0 {
			return "", 0, errUnterminated
		}
		end := start + 1 + j
		if end+1 < len(line) && !isSeparator(line[end+1]) {
			return "", 0, errFirstQuote
		}
		return line[start+1 : end], end + 1, nil
	}
	end := start
	for end < len(line) && !isSeparator(line[end]) {
		end++
	}
	return line[start:end], end, nil
}

// nextWord reads one later word at start with the CommandLineToArgvW
// backslash and quote rules. A closing quote at once followed by a quote is
// refused.
func nextWord(line string, start int) (string, int, error) {
	var b strings.Builder
	inQuotes := false
	i := start
	for i < len(line) {
		if line[i] == '\\' {
			n := 0
			for i < len(line) && line[i] == '\\' {
				n++
				i++
			}
			if i < len(line) && line[i] == '"' {
				b.WriteString(strings.Repeat(`\`, n/2))
				if n%2 == 1 {
					b.WriteByte('"')
					i++
					continue
				}
			} else {
				b.WriteString(strings.Repeat(`\`, n))
				continue
			}
		}
		c := line[i]
		if c == '"' {
			if inQuotes {
				if i+1 < len(line) && line[i+1] == '"' {
					return "", 0, errQuoteQuote
				}
				inQuotes = false
			} else {
				inQuotes = true
			}
			i++
			continue
		}
		if !inQuotes && isSeparator(c) {
			return b.String(), i, nil
		}
		b.WriteByte(c)
		i++
	}
	if inQuotes {
		return "", 0, errUnterminated
	}
	return b.String(), i, nil
}

// windowsName returns the base name of a Windows path, lowercased, with one
// trailing .exe removed.
func windowsName(p string) string {
	if i := strings.LastIndexAny(p, `\/`); i >= 0 {
		p = p[i+1:]
	}
	p = strings.ToLower(p)
	return strings.TrimSuffix(p, ".exe")
}
