package quota

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

func TestProviderMap(t *testing.T) {
	cases := []struct {
		name     string
		lane     config.Lane
		provider string
	}{
		{"model prefix wins on pi", config.Lane{Harness: "pi", Model: "openai/gpt-6.1-sol"}, "openai"},
		{"kenari model", config.Lane{Harness: "pi", Model: "kenari/glm-5-3"}, "kenari"},
		{"zai model on opencode", config.Lane{Harness: "opencode", Model: "zai/glm-5.3"}, "zai"},
		{"claude harness", config.Lane{Harness: "claude", Model: "claude-opus"}, "anthropic"},
		{"codex harness", config.Lane{Harness: "codex", Model: "gpt-6.1-sol"}, "openai"},
		{"bare model on pi", config.Lane{Harness: "pi", Model: "deepseek-v4"}, ""},
		{"leading slash is not a prefix", config.Lane{Harness: "pi", Model: "/x"}, ""},
		{"leading slash keeps the harness map", config.Lane{Harness: "codex", Model: "/x"}, "openai"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Provider(tc.lane); got != tc.provider {
				t.Errorf("got %q, want %q", got, tc.provider)
			}
		})
	}

	lanes := []struct {
		provider string
		lane     string
	}{
		{"anthropic", "claude"},
		{"openai", "chatgpt"},
		{"kenari", "kenari"},
		{"zai", "zai"},
		{"deepseek", ""},
		{"", ""},
	}
	for _, tc := range lanes {
		if got := MachineLane(tc.provider); got != tc.lane {
			t.Errorf("MachineLane(%q) = %q, want %q", tc.provider, got, tc.lane)
		}
	}
}
