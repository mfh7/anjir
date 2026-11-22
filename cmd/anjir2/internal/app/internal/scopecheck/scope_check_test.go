package scopecheck

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// scopeCheckRepo writes a temp repository with the given files and a
// project.toml that holds test_cmd and the given extra text.
func scopeCheckRepo(t *testing.T, files map[string]string, extra string) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	files[".anjir2/project.toml"] = "test_cmd = \"go test ./...\"\n" + extra
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// scopeRule is one [[scope.require]] entry with the given paths.
func scopeRule(newUnder, needs string) string {
	return "\n[[scope.require]]\nnew_under = \"" + newUnder + "\"\nneeds = \"" + needs + "\"\n"
}

// TestScopeFindingsCollectsAll: Findings lists every finding, in run's order
// and with run's texts, while CheckScope still returns the first one.
func TestScopeFindingsCollectsAll(t *testing.T) {
	files := map[string]string{
		"internal/app/app.go":           "package app\n",
		"internal/depcheck/depcheck.go": "package depcheck\n",
	}
	repo := scopeCheckRepo(t, files, scopeRule("internal/", "internal/depcheck"))
	scope := []string{"internal/app", "internal/m1.go", "internal/m2.go"}
	newPaths := []string{"internal/newpkg/x.go"}
	errs, warnings, err := Findings(repo, "create internal/newpkg/x.go", scope, newPaths)
	if err != nil {
		t.Fatalf("Findings: %v", err)
	}
	want := []string{
		"scope: internal/m1.go does not exist; list it in --new if the ticket creates it",
		"scope: internal/m2.go does not exist; list it in --new if the ticket creates it",
		"scope: --new internal/newpkg/x.go is outside --scope",
		"scope: internal/newpkg is a new directory under internal/; project.toml [[scope.require]] needs internal/depcheck in --scope",
	}
	if !slices.Equal(errs, want) {
		t.Errorf("errs = %q, want %q", errs, want)
	}
	if warnings != nil {
		t.Errorf("warnings = %q, want none beside a finding", warnings)
	}
	_, err = CheckScope(repo, "create internal/newpkg/x.go", scope, newPaths)
	if err == nil || err.Error() != want[0] {
		t.Errorf("CheckScope error = %v, want %q", err, want[0])
	}
}

func TestCheckScopeRefusesMissingEntry(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	_, err := CheckScope(repo, "change internal/app/missing.go", []string{"internal/app/missing.go"}, nil)
	if err == nil {
		t.Fatal("CheckScope accepted a missing scope entry")
	}
	want := "scope: internal/app/missing.go does not exist; list it in --new if the ticket creates it"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
}

func TestCheckScopeAllowsDeclaredNew(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	warnings, err := CheckScope(repo, "create internal/foo/foo.go", []string{"internal/foo/foo.go"}, []string{"internal/foo/foo.go"})
	if err != nil {
		t.Fatalf("CheckScope: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
}

func TestCheckScopeRefusesNewOutsideScope(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	_, err := CheckScope(repo, "create internal/foo/foo.go", []string{"internal/app"}, []string{"internal/foo"})
	if err == nil {
		t.Fatal("CheckScope accepted a --new path outside the scope")
	}
	want := "scope: --new internal/foo is outside --scope"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
}

func TestCheckScopeRequireNewPackage(t *testing.T) {
	files := map[string]string{
		"internal/app/app.go":           "package app\n",
		"internal/depcheck/depcheck.go": "package depcheck\n",
	}
	want := "scope: internal/foo is a new directory under internal/; project.toml [[scope.require]] needs internal/depcheck in --scope"
	for name, rule := range map[string]string{
		"canonical": scopeRule("internal/", "internal/depcheck"),
		"unclean":   scopeRule("./internal/", "./internal/depcheck"),
		"double":    scopeRule("internal//", "internal//depcheck"),
	} {
		t.Run(name, func(t *testing.T) {
			repo := scopeCheckRepo(t, files, rule)
			_, err := CheckScope(repo, "create internal/foo/foo.go", []string{"internal/foo/foo.go"}, []string{"internal/foo/foo.go"})
			if err == nil {
				t.Fatal("CheckScope accepted a new package without internal/depcheck")
			}
			if err.Error() != want {
				t.Errorf("error = %q, want %q", err, want)
			}
			if _, err := CheckScope(repo, "create internal/foo/foo.go", []string{"internal/foo/foo.go", "internal/depcheck"}, []string{"internal/foo/foo.go"}); err != nil {
				t.Errorf("CheckScope with internal/depcheck: %v", err)
			}
		})
	}
}

func TestCheckScopeRequireExistingPackage(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, scopeRule("internal/", "internal/depcheck"))
	if _, err := CheckScope(repo, "add internal/app/x.go", []string{"internal/app/x.go"}, []string{"internal/app/x.go"}); err != nil {
		t.Errorf("CheckScope: %v", err)
	}
}

func TestCheckScopeWarnsNamedPathOutside(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{
		"internal/app/app.go":     "package app\n",
		"internal/other/other.go": "package other\n",
	}, "")
	warnings, err := CheckScope(repo, "change internal/app/app.go and internal/other/other.go:12.", []string{"internal/app"}, nil)
	if err != nil {
		t.Fatalf("CheckScope: %v", err)
	}
	want := "scope: the task names internal/other/other.go, outside --scope (fine if only read)"
	if len(warnings) != 1 || warnings[0] != want {
		t.Errorf("warnings = %v, want [%q]", warnings, want)
	}
}

func TestCheckScopeWarnsNamedPathMissing(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	warnings, err := CheckScope(repo, "create internal/newpkg/x.go", []string{"internal/app"}, nil)
	if err != nil {
		t.Fatalf("CheckScope: %v", err)
	}
	want := "scope: the task names internal/newpkg/x.go, which does not exist and is not in --new"
	if len(warnings) != 1 || warnings[0] != want {
		t.Errorf("warnings = %v, want [%q]", warnings, want)
	}
}

func TestCheckScopeNoWarningForLineRange(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	task := "read internal/app/app.go:616-618 and internal/app/app.go:3-4,"
	warnings, err := CheckScope(repo, task, []string{"internal/app"}, nil)
	if err != nil {
		t.Fatalf("CheckScope: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
}

// An open range such as :12- has no second number, so scopeCleanWord leaves the
// word whole and the named path still looks missing.
func TestCheckScopeWarnsOpenLineRange(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	warnings, err := CheckScope(repo, "read internal/app/app.go:12-", []string{"internal/app"}, nil)
	if err != nil {
		t.Fatalf("CheckScope: %v", err)
	}
	want := "scope: the task names internal/app/app.go:12-, which does not exist and is not in --new"
	if len(warnings) != 1 || warnings[0] != want {
		t.Errorf("warnings = %v, want [%q]", warnings, want)
	}
}

func TestCheckScopeNoScope(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	warnings, err := CheckScope(repo, "change internal/missing/x.go", nil, nil)
	if err != nil || warnings != nil {
		t.Errorf("CheckScope = %v, %v; want nil, nil", warnings, err)
	}
}
