package assets

import (
	_ "embed"
	"errors"
	"fmt"
	"sync"

	"github.com/BurntSushi/toml"
)

//go:embed models.toml
var modelsTOML []byte

// Models returns the text of models.toml, the context window of each model.
func Models() ([]byte, error) {
	if len(modelsTOML) == 0 {
		return nil, errors.New("assets/models.toml: empty")
	}
	return append([]byte(nil), modelsTOML...), nil
}

type modelsFile struct {
	Models map[string]struct {
		Window int `toml:"window"`
	} `toml:"models"`
}

var (
	windowsOnce sync.Once
	windows     map[string]int
	windowsErr  error
)

// ModelWindows returns the context window in tokens of each model in
// models.toml. A broken file, an empty table, an unknown key or a window that
// is not positive is an error. The result is a copy.
func ModelWindows() (map[string]int, error) {
	windowsOnce.Do(func() { windows, windowsErr = parseModels(string(modelsTOML)) })
	if windowsErr != nil {
		return nil, windowsErr
	}
	out := make(map[string]int, len(windows))
	for k, v := range windows {
		out[k] = v
	}
	return out, nil
}

// parseModels decodes the text of models.toml.
func parseModels(text string) (map[string]int, error) {
	var doc modelsFile
	md, err := toml.Decode(text, &doc)
	if err != nil {
		return nil, fmt.Errorf("assets/models.toml: %w", err)
	}
	if u := md.Undecoded(); len(u) > 0 {
		return nil, fmt.Errorf("assets/models.toml: unknown key %q", u[0].String())
	}
	if len(doc.Models) == 0 {
		return nil, errors.New("assets/models.toml: no models")
	}
	out := make(map[string]int, len(doc.Models))
	for id, m := range doc.Models {
		if m.Window <= 0 {
			return nil, fmt.Errorf("assets/models.toml: model %q: window must be positive, got %d", id, m.Window)
		}
		out[id] = m.Window
	}
	return out, nil
}
