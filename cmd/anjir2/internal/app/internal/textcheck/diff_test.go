package textcheck

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
)

// diffSpans is a brief whose Acceptance section quotes the given spans in
// backticks, with a launch line below it.
func diffSpans(spans ...string) ([]byte, int) {
	lines := []string{"## Acceptance", ""}
	for _, s := range spans {
		lines = append(lines, "`"+s+"`")
	}
	lines = append(lines, "", `anjir2 run "do it" --scope a.go`)
	return []byte(strings.Join(lines, "\n") + "\n"), len(lines)
}

// TestDiffFormMergeBase: a merge-base span and a three-dot range pass, a bare
// base branch is one finding, a longer word is not the branch, the branch given
// decides, and the launch line is not read.
func TestDiffFormMergeBase(t *testing.T) {
	t.Run("bare main", func(t *testing.T) {
		text, launch := diffSpans(
			`git diff --name-only "$(git merge-base HEAD main)"`,
			"git diff --name-only main...HEAD",
			"git diff --name-only main",
			"git diff --name-only origin/main",
			"git diff --name-only HEAD",
		)
		got := DiffForm(text, launch, "main")
		want := []string{fmt.Sprintf(
			"acceptance: %q compares with main, which moves under a running task; "+
				`use "$(git merge-base HEAD main)" or main...HEAD`,
			"git diff --name-only main")}
		if !equalStrings(pinLineTexts(got, briefcheck.TagFail), want) {
			t.Errorf("findings = %q, want %q", pinLineTexts(got, briefcheck.TagFail), want)
		}
	})
	t.Run("another branch", func(t *testing.T) {
		text, launch := diffSpans(
			"git diff --name-only main",
			"git diff --name-only trunk",
		)
		got := DiffForm(text, launch, "trunk")
		want := []string{fmt.Sprintf(
			"acceptance: %q compares with trunk, which moves under a running task; "+
				`use "$(git merge-base HEAD trunk)" or trunk...HEAD`,
			"git diff --name-only trunk")}
		if !equalStrings(pinLineTexts(got, briefcheck.TagFail), want) {
			t.Errorf("findings = %q, want %q", pinLineTexts(got, briefcheck.TagFail), want)
		}
	})
	t.Run("no finding", func(t *testing.T) {
		text := []byte("## Acceptance\n\n" + `"git diff --name-only main"` + "\n\n`git diff --name-only main...HEAD`\n")
		got := DiffForm(text, 0, "main")
		want := []string{"acceptance: 1 git diff --name-only spans, none compares with main"}
		if !equalStrings(pinLineTexts(got, briefcheck.TagOK), want) {
			t.Errorf("ok lines = %q, want %q", pinLineTexts(got, briefcheck.TagOK), want)
		}
	})
	t.Run("no span", func(t *testing.T) {
		text, launch := diffSpans("go test ./...")
		got := DiffForm(text, launch, "main")
		want := []string{"acceptance: no git diff --name-only span"}
		if !equalStrings(pinLineTexts(got, briefcheck.TagSkip), want) {
			t.Errorf("skip lines = %q, want %q", pinLineTexts(got, briefcheck.TagSkip), want)
		}
	})
	t.Run("a span before the first heading", func(t *testing.T) {
		lines := []string{
			"`git diff --name-only main`",
			"",
			"## Brief questions",
			"",
			"1 Goal: one",
			"",
			`anjir2 run "do it" --scope a.go`,
		}
		got := DiffForm([]byte(strings.Join(lines, "\n")+"\n"), len(lines), "main")
		want := []string{fmt.Sprintf(
			"acceptance: %q compares with main, which moves under a running task; "+
				`use "$(git merge-base HEAD main)" or main...HEAD`,
			"git diff --name-only main")}
		if !equalStrings(pinLineTexts(got, briefcheck.TagFail), want) {
			t.Errorf("findings = %q, want %q", pinLineTexts(got, briefcheck.TagFail), want)
		}
	})
	t.Run("a span on the launch line not read", func(t *testing.T) {
		text := []byte("## Acceptance\n\n`git diff --name-only main`\n")
		got := DiffForm(text, 3, "main")
		if len(got) != 1 || got[0].Tag != briefcheck.TagSkip {
			t.Errorf("lines = %#v, want the skip line", got)
		}
	})
}
