package config

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"
)

// PermissionsConfig is the [permissions] section: the commands a manager may
// allow at a permission prompt.
type PermissionsConfig struct {
	Allow []PermissionAllow `toml:"allow"`
}

// PermissionAllow is one [[permissions.allow]] entry: a command and its
// options.
type PermissionAllow struct {
	Command string   `toml:"command"`
	Options []string `toml:"options"`
}

// checkPermissions validates the [permissions] section: its keys, each allow
// entry's command, its words and options, and duplicate commands.
func checkPermissions(p *Project, md toml.MetaData, path string, uk *unknownKeys) error {
	for _, k := range md.Undecoded() {
		if len(k) < 2 || k[0] != "permissions" {
			continue
		}
		var msg string
		switch {
		case len(k) == 2:
			msg = fmt.Sprintf("unknown key %q in [permissions] in %s: it takes allow", k[1], path)
		case len(k) == 3 && k[1] == "allow":
			msg = fmt.Sprintf("unknown key %q in [[permissions.allow]] in %s: an entry takes command and options", k[2], path)
		}
		if msg != "" {
			if err := uk.note(msg); err != nil {
				return err
			}
		}
	}
	seen := map[string]int{}
	for i, e := range p.Permissions.Allow {
		n := i + 1
		fail := func(f string, a ...any) error {
			return fmt.Errorf("[[permissions.allow]] entry %d in %s: "+f, append([]any{n, path}, a...)...)
		}
		if e.Command == "" {
			return fail("command is empty")
		}
		if bad := badCommand(e.Command); bad != "" {
			return fail("command %q %s", e.Command, bad)
		}
		for _, w := range strings.Split(e.Command, " ")[1:] {
			if strings.HasPrefix(w, "-") {
				return fail("command %q has word %q starting with '-'", e.Command, w)
			}
		}
		for _, o := range e.Options {
			if !strings.HasPrefix(o, "-") || strings.ContainsAny(o, "= ") {
				return fail("option %q must start with '-' and hold no '=' or space", o)
			}
		}
		if prev, ok := seen[e.Command]; ok {
			return fail("command %q is already in entry %d", e.Command, prev)
		}
		seen[e.Command] = n
	}
	return nil
}

// badCommand reports what is wrong with a command, or "" when it is valid.
func badCommand(command string) string {
	if strings.Contains(command, "  ") || strings.HasPrefix(command, " ") || strings.HasSuffix(command, " ") {
		return "has a space that is not single"
	}
	for _, r := range command {
		if r != ' ' && !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' && r != '_' && r != '-' {
			return fmt.Sprintf("holds %q, which is not a letter, digit, '.', '_' or '-'", r)
		}
	}
	return ""
}
