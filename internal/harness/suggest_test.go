package harness_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestEmbeddedSuggestions pins the aliases each harness's own --help text shows (read on 2026-11-14):
// claude --help, --model: "'fable', 'opus', or 'sonnet'", listed in init's preference order, the costliest
// last; pi --help, examples "--model sonnet:high" and "--models sonnet:high,haiku:low". codex and opencode show
// none; omp is not installed.
func TestEmbeddedSuggestions(t *testing.T) {
	isolateHome(t)
	table := defaults(t)
	want := map[string][]string{
		"claude":   {"sonnet", "opus", "fable"},
		"codex":    {},
		"opencode": {},
		"pi":       {"sonnet", "haiku"},
		"omp":      {},
	}
	for name, models := range want {
		if got := table[name].SuggestedModels; !slices.Equal(got, models) {
			t.Errorf("%s suggested_models = %q, want %q", name, got, models)
		}
	}
	for _, name := range []string{"claude", "codex", "opencode", "pi"} {
		if got := table[name].VersionArgs; !slices.Equal(got, []string{"--version"}) {
			t.Errorf("%s version_args = %q, want [--version]", name, got)
		}
	}
	if got := table["omp"].VersionArgs; len(got) != 0 {
		t.Errorf("omp version_args = %q, want unset", got)
	}
}

func TestSuggestionKeysMergeAndValidate(t *testing.T) {
	isolateHome(t)
	t.Run("override sets", func(t *testing.T) {
		table, err := harness.Load(writeOverride(t, "[pi]\nsuggested_models = [\"x\"]\nversion_args = [\"-V\"]\n"))
		if err != nil {
			t.Fatal(err)
		}
		if got := table["pi"].SuggestedModels; !slices.Equal(got, []string{"x"}) {
			t.Errorf("models = %q", got)
		}
		if got := table["pi"].VersionArgs; !slices.Equal(got, []string{"-V"}) {
			t.Errorf("version_args = %q", got)
		}
	})
	t.Run("unset key keeps the default", func(t *testing.T) {
		table, err := harness.Load(writeOverride(t, "[pi]\ncmd = \"pi2\"\n"))
		if err != nil {
			t.Fatal(err)
		}
		if got := table["pi"].SuggestedModels; !slices.Equal(got, []string{"sonnet", "haiku"}) {
			t.Errorf("models = %q, want the default", got)
		}
		if got := table["pi"].VersionArgs; !slices.Equal(got, []string{"--version"}) {
			t.Errorf("version_args = %q, want the default", got)
		}
	})
	t.Run("empty list is a set value", func(t *testing.T) {
		table, err := harness.Load(writeOverride(t, "[claude]\nsuggested_models = []\nversion_args = []\n"))
		if err != nil {
			t.Fatal(err)
		}
		if got := table["claude"]; len(got.SuggestedModels) != 0 || len(got.VersionArgs) != 0 {
			t.Errorf("claude = %+v, want both empty", got)
		}
	})
	for name, src := range map[string]string{
		"empty model":     "[pi]\nsuggested_models = [\"\"]\n",
		"brace in model":  "[pi]\nsuggested_models = [\"a{b}\"]\n",
		"empty version":   "[pi]\nversion_args = [\"\"]\n",
		"model not array": "[pi]\nsuggested_models = \"x\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := harness.Load(writeOverride(t, src)); err == nil {
				t.Error("Load accepted it")
			}
		})
	}
}

// TestNoSuggestedModelInGoCode pins that the table stays data: no model name of the embedded table is a string
// literal in a non-test Go file of internal/harness or cmd/anjir2/internal/app.
func TestNoSuggestedModelInGoCode(t *testing.T) {
	isolateHome(t)
	var models []string
	for _, h := range defaults(t) {
		models = append(models, h.SuggestedModels...)
	}
	if len(models) == 0 {
		t.Fatal("the embedded table has no suggested model to look for")
	}
	for _, dir := range []string{".", filepath.Join("..", "..", "cmd", "anjir2", "internal", "app")} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 0 {
			t.Fatalf("no .go file in %s", dir)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range models {
				if strings.Contains(string(src), `"`+m+`"`) {
					t.Errorf("%s has the literal %q", f, m)
				}
			}
		}
	}
}

// isolateHome points HOME and CLAUDE_CONFIG_DIR at temp directories.
func isolateHome(t *testing.T) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}
