package config

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// envNameRE is what a [env] variable name looks like: letters A-Z and a-z,
// digits and _, not empty and not starting with a digit.
var envNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// checkEnv refuses an [env] key that is not a table, an invalid name, a name
// anjir2 sets or needs itself, and a value with a line feed, carriage return
// or NUL byte. The names are checked in sorted order and the first failure is
// returned.
func checkEnv(p Project, md toml.MetaData, path string) error {
	// TOML field matching ignores case, so [ENV] also reaches p.Env even
	// though md.IsDefined("env") is false; check the decoded table too.
	if !md.IsDefined("env") && p.Env == nil {
		return nil
	}
	if p.Env == nil {
		return fmt.Errorf("[env] in %s must be a table of name = \"value\"", path)
	}
	for _, name := range slices.Sorted(maps.Keys(p.Env)) {
		if !envNameRE.MatchString(name) {
			return fmt.Errorf("env.%s in %s is not a valid name: use letters A-Z and a-z, digits and _, not empty and not starting with a digit", name, path)
		}
		if envRefusedName(name) {
			return fmt.Errorf("env.%s in %s is set or needed by anjir2 itself; remove it from [env]", name, path)
		}
		if strings.ContainsAny(p.Env[name], "\n\r\x00") {
			return fmt.Errorf("env.%s in %s must not contain a line feed, carriage return or NUL byte", name, path)
		}
	}
	return nil
}

// envRefusedName reports whether name belongs to anjir2 itself: the variables
// it sets or reads, the HERDR_ table, and its own ANJIR_ and ANJIR2_ switches.
func envRefusedName(name string) bool {
	switch name {
	case "TMPDIR", "CLAUDE_CONFIG_DIR", "DISABLE_AUTO_UPDATE", "HOME", "PATH",
		"PI_CODING_AGENT_DIR", "CLAUDE_CODE_MESSAGING_SOCKET":
		return true
	}
	return strings.HasPrefix(name, "HERDR_") ||
		strings.HasPrefix(name, "ANJIR_") ||
		strings.HasPrefix(name, "ANJIR2_")
}

// EnvEntries returns the [env] entries as NAME=value in name order, or nil
// when the table is empty.
func (p Project) EnvEntries() []string {
	if len(p.Env) == 0 {
		return nil
	}
	entries := make([]string, 0, len(p.Env))
	for _, name := range slices.Sorted(maps.Keys(p.Env)) {
		entries = append(entries, name+"="+p.Env[name])
	}
	return entries
}

// Environ builds a command's environment: base, then the [env] table, then
// own. A name of the table or of own appears once, and own wins over the table
// while the table wins over base. A name only base holds stays as it is, even
// when base holds it twice. With an empty table the result is base followed by
// own, unchanged. own itself is not deduplicated.
func (p Project) Environ(base []string, own ...string) []string {
	if len(p.Env) == 0 {
		return append(append([]string(nil), base...), own...)
	}
	ownNames := make(map[string]bool, len(own))
	for _, entry := range own {
		name, _, _ := strings.Cut(entry, "=")
		ownNames[name] = true
	}
	out := make([]string, 0, len(base)+len(p.Env)+len(own))
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		if _, inEnv := p.Env[name]; inEnv {
			continue
		}
		if ownNames[name] {
			continue
		}
		out = append(out, entry)
	}
	for _, name := range slices.Sorted(maps.Keys(p.Env)) {
		if ownNames[name] {
			continue
		}
		out = append(out, name+"="+p.Env[name])
	}
	return append(out, own...)
}
