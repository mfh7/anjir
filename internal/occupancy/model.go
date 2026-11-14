package occupancy

import (
	"strings"
)

// modelAliases maps normalized model names to their canonical forms.
var modelAliases = map[string]string{
	"glm-5-3-flash":       "glm-5.3-flash",
	"deepseek-v4-1-flash": "deepseek-v4.1-flash",
	"qwen3-5-397b-a17b":   "qwen3.5-397b-a17b",
}

// NormalizeModel normalizes a model name by:
// - converting to lowercase
// - dropping the provider prefix (text up to and including the first "/")
// - dropping a ":tag" suffix such as ":free"
// - mapping through the alias table
// Unknown names stay as normalized, never guessed.
// Empty input returns "".
func NormalizeModel(s string) string {
	if s == "" {
		return ""
	}

	// Lowercase
	s = strings.ToLower(s)

	// Drop provider prefix (up to and including first "/")
	if i := strings.Index(s, "/"); i >= 0 {
		s = s[i+1:]
	}

	// Drop ":tag" suffix
	if i := strings.Index(s, ":"); i >= 0 {
		s = s[:i]
	}

	// Apply alias mapping
	if alias, ok := modelAliases[s]; ok {
		return alias
	}

	return s
}
