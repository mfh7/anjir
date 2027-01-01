package permcheck

import (
	"fmt"
	"runtime"
	"strings"
)

// windows selects the Windows text rules and the junction disk rule.
var windows = runtime.GOOS == "windows"

// pathTextReason returns the refusal reason for candidate as text, or "".
// With win false it applies only the ".." and ".git" part rules.
func pathTextReason(candidate string, win bool) string {
	if !win {
		if bad := badPart(candidate, false); bad != "" {
			return fmt.Sprintf("a path part is %q", bad)
		}
		return ""
	}
	s := winWildcardBase(candidate)
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, `\`) {
		return `a path starting with "/" or "\" is refused on Windows`
	}
	if hasBareDrive(s) {
		return `a drive letter with no "/" or "\" after it is refused on Windows`
	}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '/' || r == '\\' })
	for _, p := range parts {
		if p == ".." {
			return `a path part is ".."`
		}
		if isGitPart(p, true) {
			return `a path part is ".git"`
		}
	}
	for _, p := range parts {
		if p != "." && (strings.HasSuffix(p, ".") || strings.HasSuffix(p, " ")) {
			return "a path part ends with a dot or a space, refused on Windows"
		}
		if strings.Contains(p, ":$") {
			return `a path part holds ":$", refused on Windows`
		}
	}
	return ""
}

// winWildcardBase returns the text before a trailing "..." wildcard, or s.
func winWildcardBase(s string) string {
	i := strings.LastIndexAny(s, `/\`)
	if s[i+1:] != "..." {
		return s
	}
	if i < 0 {
		return "."
	}
	return s[:i+1]
}

// hasBareDrive reports whether s starts with one ASCII letter and a colon that
// is not followed by a separator.
func hasBareDrive(s string) bool {
	if len(s) < 2 || s[1] != ':' {
		return false
	}
	c := s[0]
	if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
		return false
	}
	return len(s) == 2 || (s[2] != '/' && s[2] != '\\')
}

// badPart returns the first forbidden part of s (".." or ".git"), or "".
// With win true parts split at "\" too, and ".git" matches up to its first ":".
func badPart(s string, win bool) string {
	var parts []string
	if win {
		parts = strings.FieldsFunc(s, func(r rune) bool { return r == '/' || r == '\\' })
	} else {
		parts = strings.Split(s, "/")
	}
	for _, p := range parts {
		if p == ".." {
			return ".."
		}
		if isGitPart(p, win) {
			return ".git"
		}
	}
	return ""
}

// isGitPart reports whether p is ".git", compared before its first colon on
// Windows.
func isGitPart(p string, win bool) bool {
	if win {
		if i := strings.IndexByte(p, ':'); i >= 0 {
			p = p[:i]
		}
	}
	return strings.EqualFold(p, ".git")
}
