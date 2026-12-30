package config_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestQuotaAskNever: quota_ask = 0 means never ask, on a model's table and at
// the top level. A model's own line wins over the project's, the project's
// line wins over the default 10, and the top-level key is refused outside 0 to
// 100 with the value named.
func TestQuotaAskNever(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	t.Run("model line 0", func(t *testing.T) {
		p, err := loadStall(t, "\n[models.\"zai/glm-5.3\"]\nquota_ask = 0\n")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if got := p.QuotaAsk("zai/glm-5.3"); got != 0 {
			t.Errorf("QuotaAsk(zai/glm-5.3) = %d, want 0", got)
		}
		if got := p.QuotaAsk("opus"); got != 10 {
			t.Errorf("QuotaAsk(opus) = %d, want the default 10", got)
		}
	})

	t.Run("project line 0", func(t *testing.T) {
		p, err := loadStall(t, "quota_ask = 0\n")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		for _, model := range []string{"opus", "kenari/deepseek-v4-1-flash", "any/model"} {
			if got := p.QuotaAsk(model); got != 0 {
				t.Errorf("QuotaAsk(%s) = %d, want the project's 0", model, got)
			}
		}
	})

	t.Run("model line wins over project line", func(t *testing.T) {
		p, err := loadStall(t, "quota_ask = 0\n\n[models.\"openai/gpt-6.2-sol\"]\nquota_ask = 5\n")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if got := p.QuotaAsk("openai/gpt-6.2-sol"); got != 5 {
			t.Errorf("QuotaAsk(openai/gpt-6.2-sol) = %d, want its own 5", got)
		}
		if got := p.QuotaAsk("opus"); got != 0 {
			t.Errorf("QuotaAsk(opus) = %d, want the project's 0", got)
		}
	})

	t.Run("model table without quota_ask takes the project line", func(t *testing.T) {
		p, err := loadStall(t, "quota_ask = 0\n\n[models.\"zai/glm-5.3\"]\nmax_changed_lines = 600\n")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if got := p.QuotaAsk("zai/glm-5.3"); got != 0 {
			t.Errorf("QuotaAsk(zai/glm-5.3) = %d, want the project's 0", got)
		}
	})

	t.Run("project line set", func(t *testing.T) {
		p, err := loadStall(t, "quota_ask = 3\n")
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if got := p.QuotaAsk("opus"); got != 3 {
			t.Errorf("QuotaAsk(opus) = %d, want the project's 3", got)
		}
	})

	t.Run("project line refused", func(t *testing.T) {
		for _, value := range []int{-1, 101} {
			dir := writeQuotaRepo(t, fmt.Sprintf("test_cmd = \"true\"\nquota_ask = %d\n", value))
			path := filepath.Join(dir, ".anjir2", "project.toml")
			_, err := config.Load(dir)
			if err == nil {
				t.Errorf("quota_ask = %d: Load accepted it", value)
				continue
			}
			for _, want := range []string{"quota_ask in " + path + " must be 0 (never ask) to 100", fmt.Sprintf("got %d", value)} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("quota_ask = %d: error %q lacks %q", value, err, want)
				}
			}
		}
	})
}
