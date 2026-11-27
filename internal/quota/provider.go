package quota

import (
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
)

// Provider names whose plan quota a lane spends: the model's own prefix, or
// the harness's provider when the model has none.
func Provider(lane config.Lane) string {
	if i := strings.Index(lane.Model, "/"); i > 0 {
		return lane.Model[:i]
	}
	switch lane.Harness {
	case "claude":
		return "anthropic"
	case "codex":
		return "openai"
	}
	return ""
}

// MachineLane maps a provider to its quota lane name, "" when it has none.
func MachineLane(provider string) string {
	switch provider {
	case "anthropic":
		return "claude"
	case "openai":
		return "openai"
	case "kenari":
		return "kenari"
	case "zai":
		return "zai"
	}
	return ""
}
