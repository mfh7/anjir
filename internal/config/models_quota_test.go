package config_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// writeQuotaRepo writes a project.toml holding body and returns the repo root,
// for the tests that need both Load and LoadForRead on one file.
func writeQuotaRepo(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestQuotaAskDefaultAndSet: a model table without quota_ask asks at 10, a set
// line is read for that model only, and the line is per provider and model.
func TestQuotaAskDefaultAndSet(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	p, err := loadStall(t, "\n[models.\"zai/glm-5.3\"]\nquota_ask = 25\n")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := p.QuotaAsk("zai/glm-5.3"); got != 25 {
		t.Errorf("QuotaAsk(zai/glm-5.3) = %d, want 25", got)
	}
	if got := p.QuotaAsk("kenari/glm-5-3"); got != 10 {
		t.Errorf("QuotaAsk(kenari/glm-5-3) = %d, want the default 10", got)
	}
	if got := p.QuotaAsk("opus"); got != 10 {
		t.Errorf("QuotaAsk(opus) = %d, want the default 10", got)
	}
}

// TestQuotaAskRefused: a negative line and a line above 100 are config errors,
// and the text names the table and the value.
func TestQuotaAskRefused(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for _, value := range []int{-1, 101} {
		dir := writeQuotaRepo(t, fmt.Sprintf("test_cmd = \"true\"\n\n[models.\"zai/glm-5.3\"]\nquota_ask = %d\n", value))
		path := filepath.Join(dir, ".anjir2", "project.toml")
		_, err := config.Load(dir)
		if err == nil {
			t.Errorf("quota_ask = %d: Load accepted it", value)
			continue
		}
		for _, want := range []string{`[models."zai/glm-5.3"] in ` + path + ": quota_ask must be 0 (never ask) to 100", fmt.Sprintf("got %d", value)} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("quota_ask = %d: error %q lacks %q", value, err, want)
			}
		}
	}
}

// TestModelsTableOnlyQuotaAsk: a table with only quota_ask is a valid table,
// and an unknown key is still refused with the full key list.
func TestModelsTableOnlyQuotaAsk(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	p, err := loadStall(t, "\n[models.\"zai/glm-5.3\"]\nquota_ask = 30\n")
	if err != nil {
		t.Fatalf("a table with only quota_ask: %v", err)
	}
	if got := p.QuotaAsk("zai/glm-5.3"); got != 30 {
		t.Errorf("QuotaAsk = %d, want 30", got)
	}

	_, err = loadStall(t, "\n[models.\"zai/glm-5.3\"]\nquota_ask = 30\nfuture_key = 1\n")
	if err == nil || !strings.Contains(err.Error(), "it takes window, max_changed_lines, not_during or quota_ask") {
		t.Fatalf("unknown key: error = %v, want the key list with quota_ask", err)
	}
}

// TestQuotaThresholdRetired: the retired key is refused by Load with one
// message that says what replaced it, and LoadForRead reports the same text as
// a warning and loads the rest of the file.
func TestQuotaThresholdRetired(t *testing.T) {
	dir := writeQuotaRepo(t, "test_cmd = \"true\"\nquota_threshold = 30\n")
	path := filepath.Join(dir, ".anjir2", "project.toml")

	_, loadErr := config.Load(dir)
	if loadErr == nil {
		t.Fatal("Load accepted the retired quota_threshold key")
	}
	for _, want := range []string{
		"quota_threshold in " + path + " is retired",
		`[models."<model>"] quota_ask line (default 10)`,
		"remove the key",
	} {
		if !strings.Contains(loadErr.Error(), want) {
			t.Errorf("error %q lacks %q", loadErr, want)
		}
	}
	if strings.Contains(loadErr.Error(), "update anjir2") {
		t.Errorf("error %q carries the unknown-key suffix", loadErr)
	}

	p, warns, err := config.LoadForRead(dir)
	if err != nil {
		t.Fatalf("LoadForRead: %v", err)
	}
	if p.TestCmd != "true" {
		t.Errorf("LoadForRead TestCmd = %q, want true", p.TestCmd)
	}
	if len(warns) != 1 || warns[0] != loadErr.Error() {
		t.Errorf("LoadForRead warnings = %q, want the one retired-key text %q", warns, loadErr)
	}
}
