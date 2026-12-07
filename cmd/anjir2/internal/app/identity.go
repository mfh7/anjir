package app

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// identityHint names the cure for a repository whose commits have no author.
const identityHint = `set it with git config user.name "Your Name" and git config user.email "you@example.com" ` +
	`(add --global for every repository), then run again`

// identityTexts are git's own words, in the C locale, for an identity it
// cannot use (git's ident.c, fmt_ident): the hint it prints before a missing or
// disabled name or email, and the refusal of an empty name.
var identityTexts = []string{"Please tell me who you are", "empty ident name"}

// checkGitIdentity refuses work in a repository where git cannot name the
// author and the committer of a commit. anjir2 commits the writer's changes in
// the task worktree and, in squash mode, the landing on the base branch; both
// fail without them, after the work is done. git var reads the same config,
// environment variables and fallbacks as git commit. Only a failure git
// reports as a missing identity gets the cure; any other failure returns
// git's own last line, or the exec error when git printed nothing.
func checkGitIdentity(repo string) error {
	for _, who := range []string{"author", "committer"} {
		v := "GIT_" + strings.ToUpper(who) + "_IDENT"
		cmd := exec.Command("git", "var", v)
		cmd.Dir = repo
		// git translates its messages; the C locale keeps identityTexts matchable.
		cmd.Env = append(os.Environ(), "LC_ALL=C", "LANGUAGE=")
		out, err := cmd.CombinedOutput()
		if err == nil {
			continue
		}
		text := strings.TrimSpace(string(out))
		switch {
		case text == "":
			return fmt.Errorf("repo %s: git var %s: %w", repo, v, err)
		case slices.ContainsFunc(identityTexts, func(s string) bool { return strings.Contains(text, s) }):
			return fmt.Errorf("repo %s has no git identity for commits: the %s is unknown (%s); %s", repo, who, lastLine(text), identityHint)
		default:
			return fmt.Errorf("repo %s: git var %s failed: %s", repo, v, lastLine(text))
		}
	}
	return nil
}

// lastLine returns the last line of git's trimmed output, its fatal line.
func lastLine(text string) string {
	lines := strings.Split(text, "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
