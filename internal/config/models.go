package config

import (
	"fmt"
	"sort"

	"github.com/BurntSushi/toml"
)

// ModelOverride is one [models."<id>"] table of project.toml: the context
// window of a model, in tokens. It wins over assets/models.toml and loses to
// the ledger settings refresh.<seat>.window and refresh.window.
type ModelOverride struct {
	Window int `toml:"window"`
}

// checkModels refuses a [models."<id>"] table whose window is not positive,
// or that has a key other than window. An absent window is not positive.
func checkModels(p Project, md toml.MetaData, path string) error {
	for _, k := range md.Undecoded() {
		if len(k) >= 2 && k[0] == "models" {
			return fmt.Errorf("unknown key %q in [models.%q] in %s: it takes window", k[len(k)-1], k[1], path)
		}
	}
	ids := make([]string, 0, len(p.Models))
	for id := range p.Models {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if w := p.Models[id].Window; w <= 0 {
			return fmt.Errorf("[models.%q] in %s: window must be a positive number of tokens, got %d", id, path, w)
		}
	}
	return nil
}

// ModelWindows returns the project's window per model id, for ctxmeter.
func (p Project) ModelWindows() map[string]int {
	out := make(map[string]int, len(p.Models))
	for id, m := range p.Models {
		out[id] = m.Window
	}
	return out
}
