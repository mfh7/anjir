package textcheck

import (
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
)

// DiffForm checks the brief's acceptance diff spans: a `git diff --name-only`
// span that compares with the base branch as a bare revision moves under a
// running task, so it is a finding. The merge-base form and a three-dot range
// pass. The launch line and fenced lines are not read, as in the pins check.
func DiffForm(text []byte, launchLine int, branch string) []briefcheck.Line {
	var counted []string
	for _, b := range blocks(text, launchLine) {
		for _, s := range spansOf(b.read, false) {
			if strings.Contains(s, "git diff") && strings.Contains(s, "--name-only") {
				counted = append(counted, s)
			}
		}
	}
	if len(counted) == 0 {
		return []briefcheck.Line{{Tag: briefcheck.TagSkip,
			Text: "acceptance: no git diff --name-only span"}}
	}
	var out []briefcheck.Line
	for _, s := range counted {
		if strings.Contains(s, "merge-base") || strings.Contains(s, "...") {
			continue
		}
		if !namesBranch(s, branch) {
			continue
		}
		out = append(out, briefcheck.Line{Tag: briefcheck.TagFail, Text: fmt.Sprintf(
			"acceptance: %q compares with %s, which moves under a running task; "+
				`use "$(git merge-base HEAD %s)" or %s...HEAD`, s, branch, branch, branch)})
	}
	if len(out) == 0 {
		return []briefcheck.Line{{Tag: briefcheck.TagOK, Text: fmt.Sprintf(
			"acceptance: %d git diff --name-only spans, none compares with %s", len(counted), branch)}}
	}
	return out
}

// namesBranch reports whether one of the span's space-separated words, with its
// quotes trimmed, equals branch. A longer word such as "origin/main" or
// "main..HEAD" is not the bare branch.
func namesBranch(span, branch string) bool {
	for _, w := range strings.Fields(span) {
		if strings.Trim(w, `"'`) == branch {
			return true
		}
	}
	return false
}
