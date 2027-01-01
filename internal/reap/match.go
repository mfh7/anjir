package reap

import (
	"os"
	"runtime"
	"strings"
)

type pathRules struct {
	windows bool
	temp    string
}

// systemRules returns the path rules of the running system.
func systemRules() pathRules {
	return pathRules{windows: runtime.GOOS == "windows", temp: os.TempDir()}
}

// namesAny reports whether command names one of marks as a whole path.
func (r pathRules) namesAny(command string, marks []string) bool {
	if r.windows {
		command = normalizeWindows(command)
	}
	for _, mark := range marks {
		for _, form := range r.markForms(mark) {
			for off := 0; off < len(command); {
				i := strings.Index(command[off:], form)
				if i < 0 {
					break
				}
				i += off
				if r.leftOK(command, i, form) && r.rightOK(command, i+len(form)) {
					return true
				}
				off = i + 1
			}
		}
	}
	return false
}

// atOrBelowAny reports whether cwd is a mark or below one, on path boundaries.
func (r pathRules) atOrBelowAny(cwd string, marks []string) bool {
	if r.windows {
		cwd = normalizeWindows(cwd)
	}
	for _, mark := range marks {
		for _, form := range r.markForms(mark) {
			if cwd != "" && (cwd == form || strings.HasPrefix(cwd, form+"/")) {
				return true
			}
		}
	}
	return false
}

func (r pathRules) markForms(mark string) []string {
	if r.windows {
		return windowsMarkForms(mark, r.temp)
	}
	if m := strings.TrimRight(mark, "/"); strings.HasPrefix(m, "/") {
		return []string{m}
	}
	return nil
}

// leftOK reports whether the text before i bounds form: the start of the
// command, or a separator. On Windows a colon that ends a drive letter is not
// a boundary before the /c/ and /tmp forms, whose drive paths it would split.
func (r pathRules) leftOK(command string, i int, form string) bool {
	if i == 0 {
		return true
	}
	if r.windows {
		if command[i-1] == ':' {
			return !strings.HasPrefix(form, "/") || !isDriveColon(command, i-1)
		}
		return strings.IndexByte(" ='\";", command[i-1]) >= 0
	}
	return strings.IndexByte(" ='\":", command[i-1]) >= 0
}

func (r pathRules) rightOK(command string, end int) bool {
	if r.windows {
		return end == len(command) || strings.IndexByte(`/ ;"'`, command[end]) >= 0
	}
	return end == len(command) || command[end] == '/' || command[end] == ' '
}

func normalizeWindows(s string) string { return strings.ReplaceAll(strings.ToLower(s), `\`, "/") }

// windowsMarkForms returns the mark, /c/... for a drive path, /tmp/... below temp.
func windowsMarkForms(mark, temp string) []string {
	m, t := strings.TrimRight(normalizeWindows(mark), "/"), strings.TrimRight(normalizeWindows(temp), "/")
	if m == "" || m == t || !isWindowsDriveAbs(m) && !isWindowsUNCAbs(m) {
		return nil
	}
	if !isWindowsDriveAbs(m) {
		return []string{m}
	}
	forms := []string{m, "/" + m[:1] + m[2:]}
	if isWindowsDriveAbs(t) && strings.HasPrefix(m, t+"/") {
		forms = append(forms, "/tmp"+m[len(t):])
	}
	return forms
}

func isWindowsDriveAbs(s string) bool {
	return len(s) >= 4 && isASCIILetter(s[0]) && s[1] == ':' && s[2] == '/'
}

func isWindowsUNCAbs(s string) bool {
	p := strings.Split(s, "/")
	return len(p) >= 5 && p[0] == "" && p[1] == "" && p[2] != "" && p[3] != "" && p[4] != ""
}

func isASCIILetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isDriveColon(command string, i int) bool {
	return i > 0 && isASCIILetter(command[i-1]) && (i == 1 || !isASCIILetter(command[i-2]) && (command[i-2] < '0' || command[i-2] > '9'))
}
