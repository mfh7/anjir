package harness

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// The output formats of a harness's model list: pi's table, one name per line,
// and codex's JSON catalog.
const (
	FormatPiTable   = "pi-table"
	FormatLines     = "lines"
	FormatCodexJSON = "codex-json"
)

var modelFormats = []string{FormatCodexJSON, FormatLines, FormatPiTable}

// contextSize matches the context column of a pi model row.
var contextSize = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?[KM]?$`)

// Model is one model a harness lists: the name its model flag takes, and the
// context size as the harness writes it, or "" when it gives none.
type Model struct {
	Name    string
	Context string
}

// ParseModels reads the output of a harness's list_models_args in format. An
// output with no model is an error, so a changed output shape is not read as
// an empty list.
func ParseModels(format, out string) ([]Model, error) {
	var models []Model
	switch format {
	case FormatPiTable:
		for _, line := range strings.Split(out, "\n") {
			f := strings.Fields(line)
			// A model row has a size such as 272K or 1.0M in its context column; the
			// header and a message such as "No models available" do not.
			if len(f) < 3 || !contextSize.MatchString(f[2]) {
				continue
			}
			models = append(models, Model{Name: f[0] + "/" + f[1], Context: f[2]})
		}
	case FormatLines:
		for _, line := range strings.Split(out, "\n") {
			if name := strings.TrimSpace(line); name != "" {
				models = append(models, Model{Name: name})
			}
		}
	case FormatCodexJSON:
		var doc struct {
			Models []struct {
				Slug          string `json:"slug"`
				ContextWindow int    `json:"context_window"`
				Visibility    string `json:"visibility"`
			} `json:"models"`
		}
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			return nil, fmt.Errorf("%s: %w", format, err)
		}
		for _, m := range doc.Models {
			if m.Slug == "" || m.Visibility == "hide" {
				continue
			}
			models = append(models, Model{Name: m.Slug, Context: tokens(m.ContextWindow)})
		}
	default:
		return nil, fmt.Errorf("unknown model list format %q", format)
	}
	if len(models) == 0 {
		return nil, errors.New(format + ": no model in the output")
	}
	return models, nil
}

// tokens writes a context size the way pi does: 272K, 1.0M; 0 is unknown.
func tokens(n int) string {
	switch {
	case n <= 0:
		return ""
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	default:
		return fmt.Sprintf("%dK", n/1000)
	}
}
