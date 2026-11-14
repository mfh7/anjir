package occupancy

import (
	"testing"
)

func TestNormalizeModel(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"empty", "", ""},
		{"provider prefix", "kenari/glm-5-3-flash", "glm-5.3-flash"},
		{"provider prefix with tag", "zai/glm-5.3-flash:free", "glm-5.3-flash"},
		{"tag only", "glm-5-3-flash:free", "glm-5.3-flash"},
		{"alias glm", "glm-5-3-flash", "glm-5.3-flash"},
		{"alias deepseek", "deepseek-v4-1-flash", "deepseek-v4.1-flash"},
		{"alias qwen", "qwen3-5-397b-a17b", "qwen3.5-397b-a17b"},
		{"no alias haiku", "haiku", "haiku"},
		{"provider prefix no alias", "kenari/haiku", "haiku"},
		{"uppercase", "KENARI/GLM-5-3-FLASH", "glm-5.3-flash"},
		{"already normalized", "glm-5.3-flash", "glm-5.3-flash"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NormalizeModel(tt.input)
			if got != tt.want {
				t.Errorf("NormalizeModel(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
