package config

import (
	"fmt"
	"sort"

	"github.com/BurntSushi/toml"
)

// ModelOverride is one [models."<id>"] table: the context window, the
// changed-line cap, and the weekly windows the model is not used in.
type ModelOverride struct {
	Window          int      `toml:"window"`
	MaxChangedLines int      `toml:"max_changed_lines"`
	NotDuring       []string `toml:"not_during"`
}

// checkModels refuses a [models."<id>"] table with an unknown key, no key, a
// non-positive window or cap, or a not_during entry that is not a window.
func checkModels(p Project, md toml.MetaData, path string, uk *unknownKeys) error {
	withUnknown := map[string]bool{}
	for _, k := range md.Undecoded() {
		if len(k) >= 2 && k[0] == "models" {
			if err := uk.note(fmt.Sprintf("unknown key %q in [models.%q] in %s: it takes window, max_changed_lines or not_during", k[len(k)-1], k[1], path)); err != nil {
				return err
			}
			withUnknown[k[1]] = true
		}
	}
	ids := make([]string, 0, len(p.Models))
	for id := range p.Models {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		m := p.Models[id]
		windowSet := md.IsDefined("models", id, "window")
		capSet := md.IsDefined("models", id, "max_changed_lines")
		notDuringSet := md.IsDefined("models", id, "not_during")
		if !windowSet && !capSet && !notDuringSet && !withUnknown[id] {
			return fmt.Errorf("[models.%q] in %s: it takes window, max_changed_lines or not_during", id, path)
		}
		if windowSet && m.Window <= 0 {
			return fmt.Errorf("[models.%q] in %s: window must be a positive number of tokens, got %d", id, path, m.Window)
		}
		if capSet && m.MaxChangedLines <= 0 {
			return fmt.Errorf("[models.%q] in %s: max_changed_lines must be a positive number of lines, got %d", id, path, m.MaxChangedLines)
		}
		for _, text := range m.NotDuring {
			if _, err := parseWindow(text); err != nil {
				return fmt.Errorf("[models.%q] in %s: not_during %q: %v", id, path, text, err)
			}
		}
	}
	return nil
}

// ModelWindows returns the project's window per model id, for ctxmeter. A
// table without a window is left out.
func (p Project) ModelWindows() map[string]int {
	out := make(map[string]int, len(p.Models))
	for id, m := range p.Models {
		if m.Window > 0 {
			out[id] = m.Window
		}
	}
	return out
}

// ModelCaps returns the project's changed-line cap per model id. Ids without
// a positive max_changed_lines are absent, which means no cap.
func (p Project) ModelCaps() map[string]int {
	out := make(map[string]int, len(p.Models))
	for id, m := range p.Models {
		if m.MaxChangedLines > 0 {
			out[id] = m.MaxChangedLines
		}
	}
	return out
}
