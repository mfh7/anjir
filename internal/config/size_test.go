package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// writeSizeRepo writes body as project.toml in a fresh temp repository.
func writeSizeRepo(t *testing.T, body string) string {
	t.Helper()
	testenv.Home(t, t.TempDir())
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestSizeDefaults: no [size] table gives the two default caps and excludes
// nothing.
func TestSizeDefaults(t *testing.T) {
	p, err := config.Load(writeSizeRepo(t, "test_cmd = \"true\"\n"))
	if err != nil {
		t.Fatalf("Load with no [size]: %v", err)
	}
	if got := p.TicketLineCap(); got != config.DefaultMaxChangedLines {
		t.Errorf("ticket line cap = %d, want %d", got, config.DefaultMaxChangedLines)
	}
	if got := p.PackageLineCap(); got != config.DefaultMaxPackageLines {
		t.Errorf("package line cap = %d, want %d", got, config.DefaultMaxPackageLines)
	}
	if p.Size.Exclude != nil {
		t.Errorf("size exclude = %q, want nil", p.Size.Exclude)
	}
	if p.SizeExcluded("a/b.go") {
		t.Error("SizeExcluded(a/b.go) = true with no exclude list")
	}
}

// TestSizeValues: the two caps and the exclude globs load as written, and 0
// keeps its meaning of off.
func TestSizeValues(t *testing.T) {
	body := "test_cmd = \"true\"\n[size]\nmax_changed_lines = 450\nmax_package_lines = 300\nexclude = [\"**/*.lock\", \"gen/**\"]\n"
	p, err := config.Load(writeSizeRepo(t, body))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := p.TicketLineCap(); got != 450 {
		t.Errorf("ticket line cap = %d, want 450", got)
	}
	if got := p.PackageLineCap(); got != 300 {
		t.Errorf("package line cap = %d, want 300", got)
	}
	for _, path := range []string{"web/package.lock", "gen/x.go"} {
		if !p.SizeExcluded(path) {
			t.Errorf("SizeExcluded(%q) = false, want true", path)
		}
	}
	if p.SizeExcluded("src/x.go") {
		t.Error("SizeExcluded(src/x.go) = true, want false")
	}

	p, err = config.Load(writeSizeRepo(t, "test_cmd = \"true\"\n[size]\nmax_changed_lines = 0\nmax_package_lines = 0\n"))
	if err != nil {
		t.Fatalf("Load with both caps 0: %v", err)
	}
	if p.TicketLineCap() != 0 || p.PackageLineCap() != 0 {
		t.Errorf("caps = %d and %d, want 0 and 0 (off)", p.TicketLineCap(), p.PackageLineCap())
	}
}

// TestSizeRefusesBadValues: a negative cap is an error that names the key, the
// file and the value, and a bad exclude glob is refused under its key.
func TestSizeRefusesBadValues(t *testing.T) {
	for _, tc := range []struct{ key, body, value string }{
		{"max_changed_lines", "[size]\nmax_changed_lines = -1\n", "-1"},
		{"max_package_lines", "[size]\nmax_package_lines = -5\n", "-5"},
	} {
		dir := writeSizeRepo(t, "test_cmd = \"true\"\n"+tc.body)
		_, err := config.Load(dir)
		if err == nil {
			t.Errorf("%s: Load accepted a negative cap", tc.key)
			continue
		}
		for _, want := range []string{
			"[size] " + tc.key + " in " + filepath.Join(dir, ".anjir2", "project.toml"),
			"must be 0 (off) or a positive number of lines, got " + tc.value,
		} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error %q lacks %q", tc.key, err, want)
			}
		}
	}

	tooMany := make([]string, 0, 65)
	for i := range 65 {
		tooMany = append(tooMany, `"gen/x`+string(rune('a'+i%26))+`.go"`)
	}
	for _, tc := range []struct {
		name, list string
	}{
		{"drive letter", `["C:/gen/**"]`},
		{"over 200 bytes", `["` + strings.Repeat("a", 201) + `"]`},
		{"65 globs", "[" + strings.Join(tooMany, ", ") + "]"},
	} {
		dir := writeSizeRepo(t, "test_cmd = \"true\"\n[size]\nexclude = "+tc.list+"\n")
		_, err := config.Load(dir)
		if err == nil {
			t.Errorf("%s: Load accepted the exclude list", tc.name)
			continue
		}
		if !strings.HasPrefix(err.Error(), "size.exclude") {
			t.Errorf("%s: error %q lacks the prefix size.exclude", tc.name, err)
		}
	}
}

// TestSizeUnknownKeyWarns: an unknown [size] key is an error in Load and a
// warning in LoadForRead, and the defaults still apply.
func TestSizeUnknownKeyWarns(t *testing.T) {
	body := "test_cmd = \"true\"\n[size]\nmax_lines = 5\n"
	_, err := config.Load(writeSizeRepo(t, body))
	var uke *config.UnknownKeyError
	if !errors.As(err, &uke) {
		t.Fatalf("Load error = %v, want a config.UnknownKeyError", err)
	}
	for _, want := range []string{`unknown key "max_lines" in [size]`, unknownKeyHint} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}

	p, warnings, err := config.LoadForRead(writeSizeRepo(t, body))
	if err != nil {
		t.Fatalf("LoadForRead: %v", err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `"max_lines"`) || !strings.Contains(warnings[0], "[size]") || !strings.HasSuffix(warnings[0], unknownKeyHint) {
		t.Errorf("warnings = %q, want one naming max_lines in [size] with the hint", warnings)
	}
	if p.TicketLineCap() != config.DefaultMaxChangedLines || p.PackageLineCap() != config.DefaultMaxPackageLines {
		t.Errorf("caps = %d and %d, want the defaults", p.TicketLineCap(), p.PackageLineCap())
	}
}

// TestSizeEmptyExcludeIsOff: an explicit empty exclude list stays non-nil and
// matches nothing.
func TestSizeEmptyExcludeIsOff(t *testing.T) {
	p, err := config.Load(writeSizeRepo(t, "test_cmd = \"true\"\n[size]\nexclude = []\n"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if p.Size.Exclude == nil {
		t.Fatal("size exclude = nil, want a non-nil empty list")
	}
	if len(p.Size.Exclude) != 0 {
		t.Errorf("size exclude = %q, want empty", p.Size.Exclude)
	}
	if p.SizeExcluded("a/b.go") {
		t.Error("SizeExcluded(a/b.go) = true with an empty exclude list")
	}
}
