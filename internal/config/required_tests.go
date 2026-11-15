package config

import (
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
)

// RequiredTests is the [required_tests] section: the command with {names} and
// the pass line with {name}; an absent section turns the check off.
type RequiredTests struct {
	Cmd  string `toml:"cmd"`
	Pass string `toml:"pass"`
}

// checkRequiredTests validates the section: both keys and both placeholders.
func checkRequiredTests(p Project, md toml.MetaData) error {
	if !md.IsDefined("required_tests") {
		return nil
	}
	if strings.TrimSpace(p.RequiredTests.Cmd) == "" {
		return fmt.Errorf("required_tests.cmd is required when [required_tests] is present")
	}
	if strings.TrimSpace(p.RequiredTests.Pass) == "" {
		return fmt.Errorf("required_tests.pass is required when [required_tests] is present")
	}
	if !strings.Contains(p.RequiredTests.Cmd, "{names}") {
		return fmt.Errorf("required_tests.cmd needs {names}: the test names joined with |")
	}
	if !strings.Contains(p.RequiredTests.Pass, "{name}") {
		return fmt.Errorf("required_tests.pass needs {name}: one test name")
	}
	return nil
}
