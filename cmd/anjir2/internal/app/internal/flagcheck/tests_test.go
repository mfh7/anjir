package flagcheck

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
	"github.com/mfh7/anjir/v2/internal/config"
)

// fakeRepo is the repository seams of the tests: one name's files, the test
// paths, the directories, and errors to answer Grep with.
type fakeRepo struct {
	files map[string][]string
	tests map[string]bool
	dirs  map[string]bool
	err   error
	errs  map[string]error
}

// Repo builds the seams from the fake.
func (f fakeRepo) Repo() Repo {
	return Repo{
		Grep: func(name string) ([]string, error) {
			if err := f.errs[name]; err != nil {
				return nil, err
			}
			if f.err != nil {
				return nil, f.err
			}
			return f.files[name], nil
		},
		IsTest: func(p string) bool { return f.tests[p] },
		IsDir:  func(p string) bool { return f.dirs[p] },
	}
}

// testLaunch is a launch with the given flags and required names.
func testLaunch(scope, newPaths, names []string) briefcheck.Launch {
	return briefcheck.Launch{Scope: scope, New: newPaths, RequiredTests: names}
}

// wantOne fails unless got is the one line with the given tag and text.
func wantOne(t *testing.T, got []briefcheck.Line, tag, text string) {
	t.Helper()
	want := []briefcheck.Line{{Tag: tag, Text: text}}
	if !slices.Equal(got, want) {
		t.Fatalf("lines = %#v, want %#v", got, want)
	}
}

func noFindings(t *testing.T, got []briefcheck.Line) {
	t.Helper()
	for _, l := range got {
		if l.Tag == briefcheck.TagFail {
			t.Errorf("unexpected FAIL line: %#v", got)
			return
		}
	}
}

// TestRequiredTestFound: a test file in --scope holds the name, so the check
// passes and counts the other test files that hold it. No --scope holds every
// path, as run's own guard reads it.
func TestRequiredTestFound(t *testing.T) {
	t.Run("in scope", func(t *testing.T) {
		r := fakeRepo{
			files: map[string][]string{"TestA": {"tests/a_test.go", "tests/b_test.go", "main.go"}},
			tests: map[string]bool{"tests/a_test.go": true, "tests/b_test.go": true},
		}
		got := Tests(testLaunch([]string{"tests"}, nil, []string{"TestA"}), nil, r.Repo())
		wantOne(t, got, briefcheck.TagOK, "tests: TestA in tests/a_test.go, +1")
	})
	t.Run("no scope", func(t *testing.T) {
		r := fakeRepo{
			files: map[string][]string{"TestA": {"other/a_test.go"}},
			tests: map[string]bool{"other/a_test.go": true},
		}
		got := Tests(testLaunch(nil, nil, []string{"TestA"}), nil, r.Repo())
		wantOne(t, got, briefcheck.TagOK, "tests: TestA in other/a_test.go")
	})
}

// TestRequiredTestFoundOutsideScopeWarns: a test file outside --scope holds the
// name, so the check warns and says the test may stay where it is.
func TestRequiredTestFoundOutsideScopeWarns(t *testing.T) {
	r := fakeRepo{
		files: map[string][]string{"TestA": {"other/a_test.go", "main.go"}},
		tests: map[string]bool{"other/a_test.go": true},
	}
	got := Tests(testLaunch([]string{"tests"}, nil, []string{"TestA"}), nil, r.Repo())
	wantOne(t, got, briefcheck.TagWarn,
		"tests: TestA is in other/a_test.go, outside --scope (fine if it runs unchanged)")
}

// TestRequiredTestMissingFinding: no test file holds the name, the brief
// declares it new, and no path can hold a new test, so the check fails.
func TestRequiredTestMissingFinding(t *testing.T) {
	r := fakeRepo{
		files: map[string][]string{"TestA": {"main.go"}},
	}
	got := Tests(testLaunch([]string{"tests"}, nil, []string{"TestA"}),
		map[string]bool{"TestA": true}, r.Repo())
	wantOne(t, got, briefcheck.TagFail,
		"tests: TestA is in no test file, and no --new or --scope path can hold a new test")
}

// TestRequiredTestUndeclaredFinding: no test file holds the name and the brief
// does not declare it new, so the check fails even when a path can hold a test.
func TestRequiredTestUndeclaredFinding(t *testing.T) {
	r := fakeRepo{
		files: map[string][]string{"TestFooo": {"main.go"}},
		dirs:  map[string]bool{"tests": true},
	}
	got := Tests(testLaunch([]string{"tests"}, nil, []string{"TestFooo"}), nil, r.Repo())
	wantOne(t, got, briefcheck.TagFail,
		`tests: TestFooo is in no test file and "## Required tests" does not declare it new`)
}

// TestRequiredTestNewFileOk: no test file holds the name yet, the brief
// declares it new, and a --new test file, a --new directory and a --scope
// directory each can hold a new test.
func TestRequiredTestNewFileOk(t *testing.T) {
	for _, tc := range []struct {
		name   string
		launch briefcheck.Launch
		tests  map[string]bool
		dirs   map[string]bool
		want   string
	}{
		{
			name:   "a new test file",
			launch: testLaunch(nil, []string{"tests/parse_test.go"}, []string{"TestA"}),
			tests:  map[string]bool{"tests/parse_test.go": true},
			want:   "tests: TestA is in no test file yet; it can go in tests/parse_test.go",
		},
		{
			name:   "a new directory",
			launch: testLaunch(nil, []string{"checks"}, []string{"TestA"}),
			want:   "tests: TestA is in no test file yet; it can go in checks",
		},
		{
			name:   "a scope directory",
			launch: testLaunch([]string{"tests"}, nil, []string{"TestA"}),
			dirs:   map[string]bool{"tests": true},
			want:   "tests: TestA is in no test file yet; it can go in tests",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := fakeRepo{
				files: map[string][]string{"TestA": {"main.go"}},
				tests: tc.tests,
				dirs:  tc.dirs,
			}
			got := Tests(tc.launch, map[string]bool{"TestA": true}, r.Repo())
			wantOne(t, got, briefcheck.TagOK, tc.want)
		})
	}
}

// TestRequiredTestUsesFilesTestsGlobs: the test-file rule is the project's
// [files] tests globs, so a default Python test file counts and a custom glob
// decides on its own.
func TestRequiredTestUsesFilesTestsGlobs(t *testing.T) {
	def := config.Project{}
	custom := config.Project{Files: config.Files{Tests: []string{"checks/**"}}}
	for _, tc := range []struct {
		name    string
		project config.Project
		scope   []string
		file    string
		want    string
	}{
		{
			name:    "default globs take a Python test file",
			project: def,
			scope:   []string{"tests"},
			file:    "tests/test_parse.py",
			want:    "tests: test_parse in tests/test_parse.py",
		},
		{
			name:    "a custom glob takes its own path",
			project: custom,
			scope:   []string{"checks"},
			file:    "checks/a.py",
			want:    "tests: test_parse in checks/a.py",
		},
		{
			name:    "the default globs reject the custom path",
			project: def,
			file:    "checks/a.py",
			want:    "tests: test_parse is in no test file, and no --new or --scope path can hold a new test",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Repo{
				Grep:   func(string) ([]string, error) { return []string{tc.file}, nil },
				IsTest: tc.project.IsTest,
				IsDir:  func(string) bool { return false },
			}
			got := Tests(testLaunch(tc.scope, nil, []string{"test_parse"}),
				map[string]bool{"test_parse": true}, r)
			if len(got) != 1 || got[0].Text != tc.want {
				t.Fatalf("lines = %#v, want the one text %q", got, tc.want)
			}
		})
	}
}

// TestRequiredTestGrepError: a failing search is one finding with the error
// text, and the next name is still checked.
func TestRequiredTestGrepError(t *testing.T) {
	r := fakeRepo{
		files: map[string][]string{"TestB": {"tests/b_test.go"}},
		tests: map[string]bool{"tests/b_test.go": true},
		errs:  map[string]error{"TestA": errors.New("git grep: boom")},
	}
	got := Tests(testLaunch(nil, nil, []string{"TestA", "TestB"}), nil, r.Repo())
	want := []briefcheck.Line{
		{Tag: briefcheck.TagFail, Text: "tests: grep failed: git grep: boom"},
		{Tag: briefcheck.TagOK, Text: "tests: TestB in tests/b_test.go"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("lines = %#v, want %#v", got, want)
	}
}

// TestAcceptanceNameChecks: acceptance names found in a test file or declared
// new pass, missing names warn, names in the required list are skipped, and the
// check checks at most 30 names. No case prints a FAIL line.
func TestAcceptanceNameChecks(t *testing.T) {
	t.Run("found", func(t *testing.T) {
		r := fakeRepo{
			files: map[string][]string{"TestA": {"tests/a_test.go"}},
			tests: map[string]bool{"tests/a_test.go": true},
		}
		got := Acceptance([]string{"TestA"}, nil, r.Repo())
		wantOne(t, got, briefcheck.TagOK, "names: 1 acceptance names found")
		noFindings(t, got)
	})
	t.Run("declared new", func(t *testing.T) {
		got := Acceptance([]string{"TestNew"}, map[string]bool{"TestNew": true}, fakeRepo{}.Repo())
		wantOne(t, got, briefcheck.TagOK, "names: 1 acceptance names found")
		noFindings(t, got)
	})
	t.Run("missing warn", func(t *testing.T) {
		got := Acceptance([]string{"TestFooo"}, nil, fakeRepo{}.Repo())
		wantOne(t, got, briefcheck.TagWarn,
			"names: TestFooo in the acceptance command is in no test file and is not declared new")
		noFindings(t, got)
	})
	t.Run("required-test skip", func(t *testing.T) {
		text := []byte("## Acceptance\n\n`go test -run TestReq`\n")
		names := briefcheck.AcceptanceNames(text, []string{"TestReq"})
		if len(names) != 0 {
			t.Fatalf("AcceptanceNames = %q, want the required test skipped", names)
		}
		got := Acceptance(names, nil, fakeRepo{}.Repo())
		wantOne(t, got, briefcheck.TagSkip, "names: no acceptance filter names")
		noFindings(t, got)
	})
	t.Run("cap 30", func(t *testing.T) {
		names := make([]string, 40)
		for i := range names {
			names[i] = fmt.Sprintf("Test%02d", i)
		}
		var calls []string
		r := Repo{
			Grep: func(name string) ([]string, error) {
				calls = append(calls, name)
				return []string{"tests/a_test.go"}, nil
			},
			IsTest: func(string) bool { return true },
			IsDir:  func(string) bool { return false },
		}
		got := Acceptance(names, nil, r)
		wantOne(t, got, briefcheck.TagWarn, "names: 10 more names not checked")
		if !slices.Equal(calls, names[:30]) {
			t.Errorf("checked names = %q, want the first 30", calls)
		}
		noFindings(t, got)
	})
}

// TestAcceptanceNameGrepErrorDeclaredNew: the grep runs before the declared-new
// check, so a grep error on a declared-new name is one grep warning.
func TestAcceptanceNameGrepErrorDeclaredNew(t *testing.T) {
	r := fakeRepo{errs: map[string]error{"TestNew": errors.New("git grep: boom")}}
	got := Acceptance([]string{"TestNew"}, map[string]bool{"TestNew": true}, r.Repo())
	wantOne(t, got, briefcheck.TagWarn, "names: grep failed for TestNew: git grep: boom")
	noFindings(t, got)
}

// TestAcceptanceNameNonTestWarns: a package name and a flag value can look like
// filter names, so each gives one warning and never a finding.
func TestAcceptanceNameNonTestWarns(t *testing.T) {
	for _, tc := range []struct {
		name    string
		command string
		want    string
	}{
		{"cargo package", `cargo test --package my_crate`, "my_crate"},
		{"seat flag", "--seat CodeWriter", "CodeWriter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := []byte("## Acceptance\n\n`" + tc.command + "`\n")
			names := briefcheck.AcceptanceNames(text, nil)
			if !slices.Equal(names, []string{tc.want}) {
				t.Fatalf("AcceptanceNames = %q, want [%q]", names, tc.want)
			}
			got := Acceptance(names, nil, fakeRepo{}.Repo())
			wantOne(t, got, briefcheck.TagWarn,
				"names: "+tc.want+" in the acceptance command is in no test file and is not declared new")
			noFindings(t, got)
		})
	}
}
