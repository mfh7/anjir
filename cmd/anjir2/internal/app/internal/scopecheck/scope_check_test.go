package scopecheck

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// scopeCheckRepo writes a temp repository with the given files, committed, and
// a project.toml that holds test_cmd and the given extra text.
func scopeCheckRepo(t *testing.T, files map[string]string, extra string) string {
	t.Helper()
	testenv.Home(t, t.TempDir())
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
	scopeGit(t, dir, "init", "-b", "main")
	scopeGit(t, dir, "config", "user.name", "Test")
	scopeGit(t, dir, "config", "user.email", "test@example.com")
	scopeGit(t, dir, "add", "-A")
	scopeGit(t, dir, "commit", "-m", "base")
	return dir
}

// scopeWrite writes a repository-relative file without adding it to git.
func scopeWrite(t *testing.T, repo, name, content string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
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

// TestCheckScopeRefusesUntrackedEntry: a path that sits in the checkout but
// that git does not track is refused, because the task's worktree will not hold
// it.
func TestCheckScopeRefusesUntrackedEntry(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	scopeWrite(t, repo, "internal/app/notes.md", "notes\n")
	_, err := CheckScope(repo, "add internal/app/notes.md", []string{"internal/app/notes.md"}, nil)
	if err == nil {
		t.Fatal("CheckScope accepted an untracked scope entry")
	}
	want := "scope: internal/app/notes.md is not tracked by git, so the task's worktree will not hold it; commit it or drop it from --scope"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
}

// TestCheckScopeRefusesIgnoredEntry is the T-646 case: a file the checkout
// holds and .git/info/exclude hides was in --scope, the run accepted it, and
// the task's worktree did not hold it.
func TestCheckScopeRefusesIgnoredEntry(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	scopeWrite(t, repo, "docs/plan.md", "plan\n")
	exclude := filepath.Join(repo, ".git", "info", "exclude")
	if err := os.WriteFile(exclude, []byte("docs/plan.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := scopeGit(t, repo, "check-ignore", "docs/plan.md"); got != "docs/plan.md" {
		t.Fatalf("git check-ignore = %q, want docs/plan.md", got)
	}
	scope := []string{"docs/plan.md", "internal/missing.go"}
	want := []string{
		"scope: docs/plan.md is not tracked by git, so the task's worktree will not hold it; commit it or drop it from --scope",
		"scope: internal/missing.go does not exist; list it in --new if the ticket creates it",
	}
	errs, _, err := Findings(repo, "add docs/plan.md", scope, nil)
	if err != nil {
		t.Fatalf("Findings: %v", err)
	}
	if !slices.Equal(errs, want) {
		t.Errorf("errs = %q, want %q", errs, want)
	}
	if _, err := CheckScope(repo, "add docs/plan.md", scope, nil); err == nil || err.Error() != want[0] {
		t.Errorf("CheckScope error = %v, want %q", err, want[0])
	}
}

// TestCheckScopeDirectoryEntryTracked: a directory entry counts as tracked when
// one tracked file sits under it, so an untracked neighbour does not refuse the
// run.
func TestCheckScopeDirectoryEntryTracked(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	scopeWrite(t, repo, "internal/app/notes.md", "notes\n")
	if _, err := CheckScope(repo, "change internal/app", []string{"internal/app"}, nil); err != nil {
		t.Errorf("CheckScope on a directory with a tracked file: %v", err)
	}
	scopeWrite(t, repo, "internal/scratch/one.go", "package scratch\n")
	scopeWrite(t, repo, "internal/scratch/two.go", "package scratch\n")
	_, err := CheckScope(repo, "change internal/scratch", []string{"internal/scratch"}, nil)
	if err == nil {
		t.Fatal("CheckScope accepted a directory that holds only untracked files")
	}
	want := "scope: internal/scratch is not tracked by git, so the task's worktree will not hold it; commit it or drop it from --scope"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
}

// TestCheckScopeUntrackedInNewAccepted: an entry under --new still passes
// untracked, as it always did.
func TestCheckScopeUntrackedInNewAccepted(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	scopeWrite(t, repo, "internal/foo/foo.go", "package foo\n")
	if _, err := CheckScope(repo, "create internal/foo/foo.go", []string{"internal/foo/foo.go"}, []string{"internal/foo/foo.go"}); err != nil {
		t.Errorf("CheckScope: %v", err)
	}
}

// TestCheckScopeGitFailure: a checkout git cannot read is a finding of its own,
// so the run stops with the cause named instead of guessing.
func TestCheckScopeGitFailure(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	if err := os.RemoveAll(filepath.Join(repo, ".git")); err != nil {
		t.Fatal(err)
	}
	_, err := CheckScope(repo, "change internal/app/app.go", []string{"internal/app/app.go"}, nil)
	if err == nil {
		t.Fatal("CheckScope accepted a checkout git cannot read")
	}
	want := "scope: check whether internal/app/app.go is tracked: "
	if !strings.HasPrefix(err.Error(), want) {
		t.Errorf("error = %q, want the prefix %q", err, want)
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

// TestCheckScopeCommaListNoWarning: a --scope or --new comma list is checked
// part by part, and an empty part is skipped.
func TestCheckScopeCommaListNoWarning(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	task := "--scope internal/app/app.go,internal/app/x.go --new internal/app/x.go,,"
	warnings, err := CheckScope(repo, task, []string{"internal/app/app.go", "internal/app/x.go"}, []string{"internal/app/x.go"})
	if err != nil {
		t.Fatalf("CheckScope: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
}

// TestCheckScopeCommaListOneMissing: a missing part of a comma list gets its
// own warning.
func TestCheckScopeCommaListOneMissing(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	warnings, err := CheckScope(repo, "read internal/app/app.go,internal/app/gone.go", []string{"internal/app"}, nil)
	if err != nil {
		t.Fatalf("CheckScope: %v", err)
	}
	want := "scope: the task names internal/app/gone.go, which does not exist and is not in --new"
	if len(warnings) != 1 || warnings[0] != want {
		t.Errorf("warnings = %v, want [%q]", warnings, want)
	}
}

// TestCheckScopeEqualsFormNoWarning: --scope= and --new= carry the same comma
// list, and the whole flag word may sit in backticks.
func TestCheckScopeEqualsFormNoWarning(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	task := "`--scope=internal/app/app.go,internal/app/x.go` --new=internal/app/x.go,,"
	warnings, err := CheckScope(repo, task, []string{"internal/app/app.go", "internal/app/x.go"}, []string{"internal/app/x.go"})
	if err != nil {
		t.Fatalf("CheckScope: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}
}

// TestCheckScopeEqualsFormFirstMissing: each accepted flag prefix names the
// first part of its comma list, bare or backticked.
func TestCheckScopeEqualsFormFirstMissing(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	want := "scope: the task names internal/app/gone.go, which does not exist and is not in --new"
	for _, prefix := range []string{"--scope=", "-scope=", "--new=", "-new="} {
		for _, form := range []struct {
			name string
			word string
		}{
			{"bare", prefix + "internal/app/gone.go,internal/app/app.go"},
			{"backticked", "`" + prefix + "internal/app/gone.go,internal/app/app.go`"},
		} {
			t.Run(prefix+"/"+form.name, func(t *testing.T) {
				warnings, err := CheckScope(repo, form.word, []string{"internal/app"}, nil)
				if err != nil {
					t.Fatalf("CheckScope: %v", err)
				}
				if len(warnings) != 1 || warnings[0] != want {
					t.Errorf("warnings = %v, want [%q]", warnings, want)
				}
			})
		}
	}
}

// TestCheckScopeOtherFlagWordUnchanged: a flag other than --scope or --new
// stays one whole word, so its comma list is never split.
func TestCheckScopeOtherFlagWordUnchanged(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	flag := "--require-tests=internal/app/gone.go,internal/app/b.go"
	for _, task := range []string{flag, "`" + flag + "`"} {
		warnings, err := CheckScope(repo, task, []string{"internal/app"}, nil)
		if err != nil {
			t.Fatalf("CheckScope: %v", err)
		}
		if len(warnings) != 0 {
			t.Errorf("task %q: warnings = %v, want none", task, warnings)
		}
	}
}

func TestCheckScopeNoScope(t *testing.T) {
	repo := scopeCheckRepo(t, map[string]string{"internal/app/app.go": "package app\n"}, "")
	warnings, err := CheckScope(repo, "change internal/missing/x.go", nil, nil)
	if err != nil || warnings != nil {
		t.Errorf("CheckScope = %v, %v; want nil, nil", warnings, err)
	}
}
