package config

import (
	"fmt"
	"sort"

	"github.com/BurntSushi/toml"
)

// defaultQuotaAsk is the percent left under which a run of a model is the
// user's decision, when neither the model's table nor the project sets
// quota_ask (D-391).
const defaultQuotaAsk = 10

// ModelOverride is one [models."<id>"] table: the context window, the
// changed-line cap, the weekly windows the model is not used in, and the
// percent left under which a run of the model asks the user.
type ModelOverride struct {
	Window          int      `toml:"window"`
	MaxChangedLines int      `toml:"max_changed_lines"`
	NotDuring       []string `toml:"not_during"`
	// QuotaAsk is the ask line of this model. A pointer, because absent means
	// the project's line and an explicit 0 means never ask.
	QuotaAsk *int `toml:"quota_ask"`
}

// checkModels refuses a [models."<id>"] table with an unknown key, no key, a
// non-positive window or cap, or a not_during entry that is not a window.
func checkModels(p Project, md toml.MetaData, path string, uk *unknownKeys) error {
	withUnknown := map[string]bool{}
	for _, k := range md.Undecoded() {
		if len(k) >= 2 && k[0] == "models" {
			if err := uk.note(fmt.Sprintf("unknown key %q in [models.%q] in %s: it takes window, max_changed_lines, not_during or quota_ask", k[len(k)-1], k[1], path)); err != nil {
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
		askSet := md.IsDefined("models", id, "quota_ask")
		if !windowSet && !capSet && !notDuringSet && !askSet && !withUnknown[id] {
			return fmt.Errorf("[models.%q] in %s: it takes window, max_changed_lines, not_during or quota_ask", id, path)
		}
		if m.QuotaAsk != nil && (*m.QuotaAsk < 0 || *m.QuotaAsk > 100) {
			return fmt.Errorf("[models.%q] in %s: quota_ask must be 0 (never ask) to 100, got %d", id, path, *m.QuotaAsk)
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

// QuotaAsk returns the ask line of a model: the percent left under which a run
// of the model is the user's decision (D-391). It is the model's quota_ask when
// set, else the project's top-level quota_ask, else 10. 0 means never ask: a
// lane is only skipped at 0 percent left. The key is the model string a lane
// carries, so two providers of one model each have their own line (D-398).
func (p Project) QuotaAsk(model string) int {
	if m, ok := p.Models[model]; ok && m.QuotaAsk != nil {
		return *m.QuotaAsk
	}
	if p.QuotaAskAll != nil {
		return *p.QuotaAskAll
	}
	return defaultQuotaAsk
}

// checkQuotaAskAll holds the top-level line to the range of a model's line.
func checkQuotaAskAll(p Project, path string) error {
	if p.QuotaAskAll != nil && (*p.QuotaAskAll < 0 || *p.QuotaAskAll > 100) {
		return fmt.Errorf("quota_ask in %s must be 0 (never ask) to 100, got %d", path, *p.QuotaAskAll)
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
