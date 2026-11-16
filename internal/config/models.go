package config

import (
	"fmt"
	"sort"

	"github.com/BurntSushi/toml"
)

// ModelOverride is one [models."<id>"] table of project.toml: the context
// window of a model, in tokens, and the most changed lines (added plus
// deleted, from numstat) the model may review. The window wins over
// assets/models.toml and loses to the ledger settings
// refresh.<seat>.window and refresh.window. An absent key means unset.
type ModelOverride struct {
	Window          int `toml:"window"`
	MaxChangedLines int `toml:"max_changed_lines"`
}

// checkModels refuses a [models."<id>"] table that sets a key other than
// window or max_changed_lines, that sets neither, or that sets one of the two
// to a non-positive number. An absent key is unset, not zero.
func checkModels(p Project, md toml.MetaData, path string, uk *unknownKeys) error {
	withUnknown := map[string]bool{}
	for _, k := range md.Undecoded() {
		if len(k) >= 2 && k[0] == "models" {
			if err := uk.note(fmt.Sprintf("unknown key %q in [models.%q] in %s: it takes window or max_changed_lines", k[len(k)-1], k[1], path)); err != nil {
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
		if !windowSet && !capSet && !withUnknown[id] {
			return fmt.Errorf("[models.%q] in %s: it takes window or max_changed_lines", id, path)
		}
		if windowSet && m.Window <= 0 {
			return fmt.Errorf("[models.%q] in %s: window must be a positive number of tokens, got %d", id, path, m.Window)
		}
		if capSet && m.MaxChangedLines <= 0 {
			return fmt.Errorf("[models.%q] in %s: max_changed_lines must be a positive number of lines, got %d", id, path, m.MaxChangedLines)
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
