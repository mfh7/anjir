package app_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// unlistedBlock changes Helper in a.go and the test helper helperB.
const unlistedBlock = "```diff\ndiff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n" +
	"@@ -1,3 +1,3 @@\n package a\n \n-func Helper() int { return 1 }\n+func Helper() int { return 2 }\n" +
	"diff --git a/b_test.go b/b_test.go\n--- a/b_test.go\n+++ b/b_test.go\n" +
	"@@ -1,3 +1,3 @@\n package a\n \n-func helperB() {}\n+func helperB() int { return 0 }\n```\n"

// TestBriefCheckUnlisted: the brief check warns, under its unlisted heading,
// about tracked files using a name a source file of the diff block declares
// that neither the diff nor the brief names; test-file names are not
// followed; a brief with no diff block has no unlisted lines.
func TestBriefCheckUnlisted(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	writeRepoFile(t, repo, "a.go", "package a\n\nfunc Helper() int { return 1 }\n")
	writeRepoFile(t, repo, "b.go", "package a\n\nvar x = Helper()\n")
	writeRepoFile(t, repo, "c.go", "package a\n\nvar y = Helper()\n")
	writeRepoFile(t, repo, "b_test.go", "package a\n\nfunc helperB() {}\n")
	writeRepoFile(t, repo, "d_test.go", "package a\n\nvar z = helperB\n")
	commitAll(t, repo, "files")
	check := func(block string) []string {
		text, launch := pinBrief("", "", "--scope a.go")
		text = append(text, "The task also reads c.go.\n"+block...)
		rep, err := app.BriefCheck(repo, text, launchReturning(app.BriefLaunch{Line: launch, Scope: []string{"a.go"}}))
		if err != nil {
			t.Fatalf("BriefCheck: %v", err)
		}
		var out []string
		for _, l := range rep.Lines {
			if strings.HasPrefix(l.Text, "unlisted: ") {
				out = append(out, l.Tag+" "+l.Text)
			}
		}
		return out
	}
	want := []string{
		"ok unlisted: names the diff block declares: 1; 1 used in files neither the diff nor the brief names (warnings, not findings):",
		"warn unlisted: Helper (a.go) is used in files neither the diff nor the brief names: b.go",
	}
	if got := check(unlistedBlock); !slices.Equal(got, want) {
		t.Errorf("unlisted lines =\n%q\nwant\n%q", got, want)
	}
	if got := check(""); len(got) != 0 {
		t.Errorf("no diff block: unlisted lines = %q, want none", got)
	}
}
