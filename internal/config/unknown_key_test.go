package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

const unknownKeyHint = "an anjir2 older than this project.toml does not know the key: update anjir2"

func writeUnknownRepo(t *testing.T, body string) string {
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

const modelsUnknown = "test_cmd = \"true\"\n[models.\"a/b\"]\nwindow = 1000\n[models.\"c/d\"]\nwindow = 2000\nfuture_key = 5\n"

func TestLoadUnknownKeyStrictWithHint(t *testing.T) {
	_, err := config.Load(writeUnknownRepo(t, modelsUnknown))
	if err == nil {
		t.Fatal("Load accepted an unknown key")
	}
	for _, want := range []string{`unknown key "future_key" in [models."c/d"]`, "it takes window, max_changed_lines, not_during or quota_ask", unknownKeyHint} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}

func TestLoadForReadUnknownKeyWarns(t *testing.T) {
	p, warns, err := config.LoadForRead(writeUnknownRepo(t, modelsUnknown))
	if err != nil {
		t.Fatal(err)
	}
	if p.TestCmd != "true" || p.ModelWindows()["a/b"] != 1000 || p.ModelWindows()["c/d"] != 2000 {
		t.Errorf("project not loaded: test_cmd %q windows %v", p.TestCmd, p.ModelWindows())
	}
	if len(warns) != 1 || !strings.Contains(warns[0], `"future_key"`) || !strings.HasSuffix(warns[0], unknownKeyHint) {
		t.Errorf("warnings = %q, want one naming future_key with the hint", warns)
	}
}

func TestLoadForReadKeepsOtherErrors(t *testing.T) {
	for name, body := range map[string]string{
		"empty test_cmd":  "test_cmd = \"\"\n",
		"bad toml":        "test_cmd = \n",
		"bad cap":         "test_cmd = \"true\"\n[models.\"a/b\"]\nmax_changed_lines = 0\n",
		"bad with future": "test_cmd = \"true\"\nstall_after_minutes = 0\n[models.\"a/b\"]\nwindow = 1\nfuture_key = 1\n",
	} {
		if _, _, err := config.LoadForRead(writeUnknownRepo(t, body)); err == nil {
			t.Errorf("%s: LoadForRead returned no error", name)
		}
	}
	if _, _, err := config.LoadForRead(t.TempDir()); err == nil {
		t.Error("missing file: LoadForRead returned no error")
	}
}

func TestLoadForReadAllFourTables(t *testing.T) {
	body := `test_cmd = "true"
[models."a/b"]
window = 1000
k_models = 1
[[scope.require]]
new_under = "x"
needs = "y"
k_scope = 1
[seats.code-writer]
k_seat = 1
[roles]
k_role = "x"
`
	p, warns, err := config.LoadForRead(writeUnknownRepo(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if p.TestCmd != "true" || len(warns) != 4 {
		t.Fatalf("test_cmd %q, warnings %q; want 4", p.TestCmd, warns)
	}
	joined := strings.Join(warns, "\n")
	for _, k := range []string{"k_models", "k_scope", "k_seat", "k_role"} {
		if !strings.Contains(joined, k) {
			t.Errorf("no warning names %s: %q", k, warns)
		}
	}
}
