package config_test

import (
	"os"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// key_env accepts an environment variable name of exactly 64 characters and
// refuses one of 65.
func TestKeyEnvLengthLimitIsInclusive(t *testing.T) {
	atLimit := "K" + strings.Repeat("_", 63)
	if len(atLimit) != 64 {
		t.Fatalf("test name has %d characters, want 64", len(atLimit))
	}
	if _, err := loadProject(t, deciderBlock("a", "openai_compat", "https://x/v1", "m", atLimit, 0)); err != nil {
		t.Fatalf("64-character key_env refused: %v", err)
	}
	_, err := loadProject(t, deciderBlock("a", "openai_compat", "https://x/v1", "m", atLimit+"_", 0))
	if err == nil || !strings.Contains(err.Error(), "key_env must be the NAME") {
		t.Fatalf("65-character key_env: err = %v; want the key_env refusal", err)
	}
}

// RepoKey resolves a relative root with filepath.Abs first, so "." and
// "./sub/.." name the current directory and get its key.
func TestRepoKeyResolvesARelativeRoot(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	want := config.RepoKey(cwd)
	for _, rel := range []string{".", "./sub/.."} {
		if got := config.RepoKey(rel); got != want {
			t.Errorf("RepoKey(%q) = %q, want %q (the key of %q)", rel, got, want, cwd)
		}
	}
}
