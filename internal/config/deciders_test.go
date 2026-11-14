package config_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// loadProject writes a project.toml with the given extra lines and loads it.
func loadProject(t *testing.T, extra string) (config.Project, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0755); err != nil {
		t.Fatal(err)
	}
	content := "test_cmd = \"go test ./...\"\n" + extra
	if err := os.WriteFile(filepath.Join(dir, ".anjir2", "project.toml"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return config.Load(dir)
}

// deciderBlock renders one [[deciders]] entry.
func deciderBlock(name, typ, baseURL, model, keyEnv string, timeout int) string {
	var sb strings.Builder
	sb.WriteString("[[deciders]]\n")
	sb.WriteString("name = \"" + name + "\"\n")
	sb.WriteString("type = \"" + typ + "\"\n")
	sb.WriteString("base_url = \"" + baseURL + "\"\n")
	sb.WriteString("model = \"" + model + "\"\n")
	if keyEnv != "" {
		sb.WriteString("key_env = \"" + keyEnv + "\"\n")
	}
	if timeout != 0 {
		sb.WriteString("timeout_seconds = " + strconv.Itoa(timeout) + "\n")
	}
	return sb.String()
}

func TestLoadDecidersSingleAndMultipleInOrder(t *testing.T) {
	one := deciderBlock("kenari", "openai_compat", "https://api.kenari.id/v1", "qwen3-5-397b-a17b:free", "KENARI_API_KEY", 30)
	p, err := loadProject(t, one)
	if err != nil {
		t.Fatalf("single decider: %v", err)
	}
	if len(p.Deciders) != 1 {
		t.Fatalf("got %d deciders, want 1", len(p.Deciders))
	}
	d := p.Deciders[0]
	if d.Name != "kenari" || d.Type != "openai_compat" || d.BaseURL != "https://api.kenari.id/v1" ||
		d.Model != "qwen3-5-397b-a17b:free" || d.KeyEnv != "KENARI_API_KEY" || d.TimeoutSeconds != 30 {
		t.Fatalf("decider = %+v", d)
	}

	two := one + deciderBlock("imajev", "openai_compat", "http://127.0.0.1:8080/v1", "imajev", "", 0)
	p, err = loadProject(t, two)
	if err != nil {
		t.Fatalf("two deciders: %v", err)
	}
	if len(p.Deciders) != 2 {
		t.Fatalf("got %d deciders, want 2", len(p.Deciders))
	}
	if p.Deciders[0].Name != "kenari" || p.Deciders[1].Name != "imajev" {
		t.Fatalf("order = %q, %q; want kenari, imajev", p.Deciders[0].Name, p.Deciders[1].Name)
	}
	// timeout_seconds 0 means the 20 second default.
	if p.Deciders[1].TimeoutSeconds != 20 {
		t.Fatalf("imajev timeout = %d, want 20", p.Deciders[1].TimeoutSeconds)
	}
}

func TestLoadDecidersValidationErrors(t *testing.T) {
	good := deciderBlock("kenari", "openai_compat", "https://api.kenari.id/v1", "m", "KENARI_API_KEY", 0)
	cases := []struct {
		name string
		line string
		want string
	}{
		{"empty name", deciderBlock("", "openai_compat", "https://x/v1", "m", "", 0), "name is required"},
		{"duplicate name", good + deciderBlock("kenari", "openai_compat", "https://y/v1", "m", "", 0), "duplicate decider name"},
		{"duplicate name case", good + deciderBlock("Kenari", "openai_compat", "https://y/v1", "m", "", 0), "duplicate decider name"},
		{"reserved rules", deciderBlock("rules", "openai_compat", "https://x/v1", "m", "", 0), "reserved"},
		{"reserved Rules", deciderBlock("Rules", "openai_compat", "https://x/v1", "m", "", 0), "reserved"},
		{"unknown type", deciderBlock("a", "jev", "https://x/v1", "m", "", 0), "openai_compat"},
		{"relative url", deciderBlock("a", "openai_compat", "/v1", "m", "", 0), "base_url"},
		{"ftp url", deciderBlock("a", "openai_compat", "ftp://x/v1", "m", "", 0), "base_url"},
		{"no host", deciderBlock("a", "openai_compat", "https:///v1", "m", "", 0), "base_url"},
		{"empty model", deciderBlock("a", "openai_compat", "https://x/v1", "", "", 0), "model is required"},
		{"timeout 121", deciderBlock("a", "openai_compat", "https://x/v1", "m", "", 121), "timeout_seconds"},
		{"timeout -1", deciderBlock("a", "openai_compat", "https://x/v1", "m", "", -1), "timeout_seconds"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadProject(t, tc.line)
			if err == nil {
				t.Fatalf("want an error containing %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want it to contain %q", err, tc.want)
			}
		})
	}
}

// A key pasted into key_env is refused, and the error never repeats the value.
func TestLoadDecidersKeyEnvValueIsNotEchoed(t *testing.T) {
	const secret = "sk-abc123def456ghi789jkl012mno345pqr678stu901"
	_, err := loadProject(t, deciderBlock("a", "openai_compat", "https://x/v1", "m", secret, 0))
	if err == nil {
		t.Fatal("want an error for a key value in key_env")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error repeats the key value: %q", err)
	}
	if !strings.Contains(err.Error(), "key_env must be the NAME of an environment variable, not the key") {
		t.Fatalf("error = %q", err)
	}
}

func TestLoadDecidersTimeoutEdges(t *testing.T) {
	for _, tc := range []struct {
		timeout int
		want    int
	}{{0, 20}, {1, 1}, {120, 120}} {
		p, err := loadProject(t, deciderBlock("a", "openai_compat", "https://x/v1", "m", "", tc.timeout))
		if err != nil {
			t.Fatalf("timeout %d: %v", tc.timeout, err)
		}
		if p.Deciders[0].TimeoutSeconds != tc.want {
			t.Fatalf("timeout %d: got %d, want %d", tc.timeout, p.Deciders[0].TimeoutSeconds, tc.want)
		}
	}
}

// The imajev example: a local endpoint with no key.
func TestLoadDecidersImajevExample(t *testing.T) {
	p, err := loadProject(t, deciderBlock("imajev", "openai_compat", "http://127.0.0.1:8080/v1", "imajev", "", 0))
	if err != nil {
		t.Fatalf("imajev: %v", err)
	}
	d := p.Deciders[0]
	if d.BaseURL != "http://127.0.0.1:8080/v1" || d.Model != "imajev" || d.KeyEnv != "" {
		t.Fatalf("decider = %+v", d)
	}
}

func TestLoadDecideThreshold(t *testing.T) {
	p, err := loadProject(t, "")
	if err != nil || p.DecideThreshold != 0.8 {
		t.Fatalf("absent: threshold = %v, %v; want 0.8", p.DecideThreshold, err)
	}
	for _, tc := range []struct {
		line string
		want float64
	}{
		{"decide_threshold = 0.5\n", 0.5},
		{"decide_threshold = 1\n", 1},
	} {
		p, err := loadProject(t, tc.line)
		if err != nil || p.DecideThreshold != tc.want {
			t.Fatalf("%q: threshold = %v, %v; want %v", tc.line, p.DecideThreshold, err, tc.want)
		}
	}
	for _, bad := range []string{
		"decide_threshold = 0\n",
		"decide_threshold = 1.01\n",
		"decide_threshold = \"high\"\n",
		"decide_threshold = nan\n",
		"decide_threshold = inf\n",
		"decide_threshold = -inf\n",
	} {
		if _, err := loadProject(t, bad); err == nil {
			t.Fatalf("%q: want an error", bad)
		}
	}
}

// Init writes only the keys it decides: no deciders and no decide_threshold.
func TestInitDoesNotWriteDeciderKeys(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Init(dir, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".anjir2", "project.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"deciders", "decide_threshold"} {
		if strings.Contains(string(data), key) {
			t.Fatalf("Init wrote %q:\n%s", key, data)
		}
	}
}
