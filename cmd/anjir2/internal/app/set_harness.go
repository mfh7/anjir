package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// legacyHarnessKeys are the old lane keys that still name a harness
// (lanekeys.go reads them after the seat keys).
var legacyHarnessKeys = []string{"worker.harness", "reviewer.harness"}

// checkHarnessValue refuses a non-empty harness key value that is not in the
// harness table (built-in plus the user's override file); empty clears.
func (a *App) checkHarnessValue(key, value string) error {
	if value == "" || !isHarnessKey(key) {
		return nil
	}
	table, err := a.harnessTable()
	if err != nil {
		return fmt.Errorf("settings key %q: %w", key, err)
	}
	if _, ok := table[value]; ok {
		return nil
	}
	names := slices.Sorted(maps.Keys(table))
	return fmt.Errorf("unknown harness %q in settings key %q: the harnesses are %s; a model provider goes in the model key, not the harness",
		value, key, strings.Join(names, ", "))
}

// isHarnessKey reports whether key is seat.<seat>.harness or a legacy key.
func isHarnessKey(key string) bool {
	if slices.Contains(legacyHarnessKeys, key) {
		return true
	}
	parts := strings.Split(key, ".")
	return len(parts) == 3 && parts[0] == "seat" && parts[2] == "harness"
}
