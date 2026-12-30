package app

import (
	"fmt"
	"strings"
	"unicode"
)

// testHostsKey is the ledger setting tests.host: the SSH names of the test
// machines, in order. It is a setting, not a key of project.toml.
const testHostsKey = "tests.host"

// splitTestHosts splits a stored tests.host value at its commas. An empty
// value is the off value and yields no names.
func splitTestHosts(value string) []string {
	if value == "" {
		return nil
	}
	return strings.Split(value, ",")
}

// checkTestHosts refuses a tests.host list with an empty name, a name that
// starts with '-' or holds white space, or the same name twice. An empty
// value turns the setting off.
func checkTestHosts(value string) error {
	if value == "" {
		return nil
	}
	seen := make(map[string]bool)
	for _, name := range splitTestHosts(value) {
		switch {
		case name == "":
			return fmt.Errorf("tests.host has an empty machine name")
		case strings.HasPrefix(name, "-"):
			return fmt.Errorf("tests.host machine name %q starts with '-'", name)
		case strings.ContainsFunc(name, unicode.IsSpace):
			return fmt.Errorf("tests.host machine name %q holds white space", name)
		case seen[name]:
			return fmt.Errorf("tests.host names the machine %q twice", name)
		}
		seen[name] = true
	}
	return nil
}
