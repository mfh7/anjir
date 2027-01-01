package usage

import (
	"strings"
	"unicode"
)

// loginRefused decides whether a provider error record is a refused login:
// status 401 or 403 on either harness, or one of pi's own message forms. The
// message is the whole errorMessage; a refresh that failed by timeout or 5xx is
// not a refused login. No provider's name is matched.
func loginRefused(harnessName string, status int, message string) bool {
	if status == 401 || status == 403 {
		return true
	}
	if harnessName != "pi" {
		return false
	}
	if strings.HasPrefix(message, "401 {") || strings.HasPrefix(message, "403 {") {
		return true
	}
	if piNamedAPIErrorRefused(message) {
		return true
	}
	return strings.HasPrefix(message, "OAuth refresh failed for ") &&
		(strings.Contains(message, "token request failed (400)") ||
			strings.Contains(message, "token request failed (401)") ||
			strings.Contains(message, "token request failed (403)"))
}

// piNamedAPIErrorRefused reports whether message starts with a provider name
// followed by " API error (401):" or " API error (403):". The name is letters,
// digits, underscores, spaces and hyphens, so a JSON body that happens to hold
// the phrase does not match.
func piNamedAPIErrorRefused(message string) bool {
	const marker = " API error ("
	i := strings.Index(message, marker)
	if i <= 0 {
		return false
	}
	for _, r := range message[:i] {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != ' ' && r != '-' {
			return false
		}
	}
	rest := message[i+len(marker):]
	return strings.HasPrefix(rest, "401):") || strings.HasPrefix(rest, "403):")
}
