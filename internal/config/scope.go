package config

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// ScopeConfig is the [scope] section: rules a repository puts on a task's
// --scope before a flow starts.
type ScopeConfig struct {
	Require []ScopeRequire `toml:"require"`
}

// ScopeRequire is one [[scope.require]] entry: a new directory directly under
// NewUnder needs Needs in the task's scope.
type ScopeRequire struct {
	NewUnder string `toml:"new_under"`
	Needs    string `toml:"needs"`
}

// checkScope validates the [scope] section, cleans its paths like --scope, and
// refuses an unknown key in a [[scope.require]] entry.
func checkScope(p *Project, md toml.MetaData, configPath string, uk *unknownKeys) error {
	for _, k := range md.Undecoded() {
		if len(k) == 3 && k[0] == "scope" && k[1] == "require" {
			if err := uk.note(fmt.Sprintf("unknown key %q in [[scope.require]] in %s: an entry takes new_under and needs", k[2], configPath)); err != nil {
				return err
			}
		}
	}
	for i := range p.Scope.Require {
		r := &p.Scope.Require[i]
		if r.NewUnder == "" {
			return fmt.Errorf("[[scope.require]] entry %d in %s: new_under is empty", i+1, configPath)
		}
		if r.Needs == "" {
			return fmt.Errorf("[[scope.require]] entry %d in %s: needs is empty", i+1, configPath)
		}
		for _, f := range []struct {
			key string
			val *string
		}{{"new_under", &r.NewUnder}, {"needs", &r.Needs}} {
			if path.IsAbs(*f.val) {
				return fmt.Errorf("[[scope.require]] entry %d in %s: %s %q is absolute; use a path relative to the repository root", i+1, configPath, f.key, *f.val)
			}
			if slices.Contains(strings.Split(*f.val, "/"), "..") {
				return fmt.Errorf("[[scope.require]] entry %d in %s: %s %q contains ..", i+1, configPath, f.key, *f.val)
			}
			*f.val = path.Clean(*f.val)
			if *f.val == "." {
				return fmt.Errorf("[[scope.require]] entry %d in %s: %s names the whole repository", i+1, configPath, f.key)
			}
		}
	}
	return nil
}
