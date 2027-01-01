package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

// inactiveEntry is one [[inactive]] table of quota.toml: a provider whose
// subscription the user declared inactive, optionally only for one harness or
// one plan.
type inactiveEntry struct {
	Provider string
	Harness  string
	Plan     string
}

// parseInactiveEntries checks the decoded inactive value of quota.toml by hand.
// It never fails the load: a wrong entry is one warning and is left out.
func parseInactiveEntries(path string, raw any) ([]inactiveEntry, []string) {
	if raw == nil {
		return nil, nil
	}
	tables, ok := inactiveTables(raw)
	if !ok {
		return nil, []string{fmt.Sprintf("%s: [[inactive]] entry 1 ignored: inactive is not an array of tables", path)}
	}
	var entries []inactiveEntry
	var warnings []string
	for i, m := range tables {
		e, why := decodeInactiveEntry(m)
		if why != "" {
			warnings = append(warnings, fmt.Sprintf("%s: [[inactive]] entry %d ignored: %s", path, i+1, why))
			continue
		}
		entries = append(entries, e)
	}
	return entries, warnings
}

// inactiveTables turns the decoded inactive value into one table per entry. A
// [[inactive]] block is an array of tables ([]any of maps); a single [inactive]
// table is one map and is refused with the same warning, since the doubled
// brackets are what makes one file hold several entries. Any other value is not
// an array of tables either.
func inactiveTables(raw any) ([]map[string]any, bool) {
	switch v := raw.(type) {
	case []map[string]any:
		return v, true
	case []any:
		out := make([]map[string]any, 0, len(v))
		for _, item := range v {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, false
			}
			out = append(out, m)
		}
		return out, true
	default:
		return nil, false
	}
}

// decodeInactiveEntry checks one [[inactive]] table: provider is required,
// harness and plan are optional, and every value is a non-empty string.
func decodeInactiveEntry(m map[string]any) (inactiveEntry, string) {
	keys := slices.Sorted(maps.Keys(m))
	for _, k := range keys {
		switch k {
		case "provider", "harness", "plan":
		default:
			return inactiveEntry{}, fmt.Sprintf("unknown key %q", k)
		}
	}
	provider, why := entryString(m, "provider", true)
	if why != "" {
		return inactiveEntry{}, why
	}
	harness, why := entryString(m, "harness", false)
	if why != "" {
		return inactiveEntry{}, why
	}
	plan, why := entryString(m, "plan", false)
	if why != "" {
		return inactiveEntry{}, why
	}
	return inactiveEntry{Provider: provider, Harness: harness, Plan: plan}, ""
}

// entryString reads one string value of an [[inactive]] table. A required
// value that is absent, and any value that is not a non-empty string, gives a
// warning reason.
func entryString(m map[string]any, key string, required bool) (string, string) {
	raw, ok := m[key]
	if !ok {
		if required {
			return "", key + " is required"
		}
		return "", ""
	}
	s, ok := raw.(string)
	if !ok {
		return "", key + " is not a string"
	}
	if strings.TrimSpace(s) == "" {
		return "", key + " is empty"
	}
	return s, ""
}

// matchesInactive reports whether an [[inactive]] entry ends the lane's
// subscription: with a plan, a successful read that reports that plan (case
// ignored); without a plan, a failed read. A harness entry applies only to its
// harness, and any matching entry is enough.
func (s Settings) matchesInactive(provider, harness string, lines []Line, readOK bool) bool {
	for _, e := range s.inactive {
		if e.Provider != provider {
			continue
		}
		if e.Harness != "" && e.Harness != harness {
			continue
		}
		if e.Plan != "" {
			if !readOK {
				continue
			}
			for _, l := range lines {
				if strings.EqualFold(e.Plan, l.Plan) {
					return true
				}
			}
			continue
		}
		if !readOK {
			return true
		}
	}
	return false
}

var (
	inactiveNoteMu sync.Mutex
	inactiveNoted  = map[string]bool{}
)

// resetInactiveNotes clears the process-wide ended-subscription note record so
// a test can observe the note again.
func resetInactiveNotes() {
	inactiveNoteMu.Lock()
	inactiveNoted = map[string]bool{}
	inactiveNoteMu.Unlock()
}

// noteInactive calls StaleNote with an ended-subscription note at most once per
// process for each text: the app builds a new Builtin per review round, so the
// record is package-wide and each home counts by its own note.
func (b *Builtin) noteInactive(note string) {
	if b.StaleNote == nil {
		return
	}
	inactiveNoteMu.Lock()
	if inactiveNoted[note] {
		inactiveNoteMu.Unlock()
		return
	}
	inactiveNoted[note] = true
	inactiveNoteMu.Unlock()
	b.StaleNote(note)
}

// inactiveNoteText is the note of an ended subscription; account is non-empty
// only for another Claude home whose credential differs from the one Read uses.
func inactiveNoteText(via, account string) string {
	if account != "" {
		via += ": " + account
	}
	return fmt.Sprintf("quota: %s: subscription not active; read as 0 percent left", via)
}

// inactiveReading reports an ended subscription: 0 percent left, no reset, and
// the one note naming the login.
func (b *Builtin) inactiveReading(via, account string) (Reading, bool, error) {
	b.noteInactive(inactiveNoteText(via, account))
	return Reading{Percent: 0, Inactive: true}, true, nil
}
