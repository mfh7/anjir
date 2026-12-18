// Package scopecheck guards a task's --scope before a flow starts: it checks
// the entries against the repository and warns about the names the brief uses
// outside the scope.
package scopecheck

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
)

// scopeMaxWarningLines caps the named-path warnings; the tail becomes a count.
const scopeMaxWarningLines = 20

var scopeLineSuffix = regexp.MustCompile(`:\d+(?:[-:]\d+)?$`)

// CheckScope checks a task's --scope against the repository before a flow
// starts: an entry must be tracked, a missing entry needs --new, a project rule
// may need another path. It returns the first finding, so a run stops where it
// always did; Findings lists them all.
func CheckScope(repo, task string, scope, newPaths []string) (warnings []string, err error) {
	errs, warnings, err := Findings(repo, task, scope, newPaths)
	switch {
	case len(errs) > 0:
		return nil, errors.New(errs[0])
	case err != nil:
		return nil, err
	}
	return warnings, nil
}

// Findings runs CheckScope's checks without stopping at the first one, so a
// brief check can list them all: every entry that is missing or that git does
// not track, every --new outside --scope, then every project [[scope.require]]
// miss, in run's order and with run's texts. err is the project config load.
// The named-path warnings come only when no finding stopped the run, as
// CheckScope always printed them.
func Findings(repo, task string, scope, newPaths []string) (errs, warnings []string, err error) {
	if len(scope) == 0 {
		return nil, nil, nil
	}
	for _, e := range scope {
		if scopeUnder(newPaths, e) {
			continue
		}
		tracked, trackErr := gitx.Tracked(repo, e)
		switch {
		case trackErr != nil:
			errs = append(errs, fmt.Sprintf("scope: check whether %s is tracked: %v", e, trackErr))
		case !tracked && scopePathExists(repo, e):
			errs = append(errs, fmt.Sprintf("scope: %s is not tracked by git, so the task's worktree will not hold it; commit it or drop it from --scope", e))
		case !tracked:
			errs = append(errs, fmt.Sprintf("scope: %s does not exist; list it in --new if the ticket creates it", e))
		}
	}
	for _, p := range newPaths {
		if !scopeIn(scope, p) {
			errs = append(errs, fmt.Sprintf("scope: --new %s is outside --scope", p))
		}
	}
	proj, err := config.Load(repo)
	if err != nil {
		return errs, nil, err
	}
	for _, r := range proj.Scope.Require {
		// Load cleans both paths; clean again so a hand-built Project matches.
		newUnder := path.Clean(r.NewUnder)
		needs := path.Clean(r.Needs)
		for _, np := range newPaths {
			rel, ok := strings.CutPrefix(np, newUnder+"/")
			if !ok {
				continue
			}
			first := strings.SplitN(rel, "/", 2)[0]
			if first == "" {
				continue
			}
			dir := newUnder + "/" + first
			if scopePathExists(repo, dir) {
				continue
			}
			if !scopeIn(scope, needs) {
				errs = append(errs, fmt.Sprintf("scope: %s is a new directory under %s/; project.toml [[scope.require]] needs %s in --scope", dir, newUnder, needs))
			}
		}
	}
	if len(errs) > 0 {
		return errs, nil, nil
	}
	return nil, scopeNamedPathWarnings(repo, task, scope, newPaths), nil
}

// scopeIn reports whether file equals an entry or sits under a directory entry
// at a "/" boundary; an empty scope holds every path.
func scopeIn(scope []string, file string) bool {
	if len(scope) == 0 {
		return true
	}
	return scopeUnder(scope, file)
}

// scopeUnder is scopeIn's rule for a list that holds nothing when empty.
func scopeUnder(scope []string, file string) bool {
	for _, s := range scope {
		dir := path.Clean(s)
		if file == dir || strings.HasPrefix(file, dir+"/") {
			return true
		}
	}
	return false
}

// scopePathExists reports whether a repository-relative path exists.
func scopePathExists(repo, p string) bool {
	_, err := os.Stat(filepath.Join(repo, filepath.FromSlash(p)))
	return err == nil
}

// scopeNamedPathWarnings reports each path the task names that sits outside the
// scope, in first-seen order.
func scopeNamedPathWarnings(repo, task string, scope, newPaths []string) []string {
	top := scopeTopDirs(repo)
	seen := map[string]bool{}
	var out []string
	for _, word := range strings.Fields(task) {
		for _, part := range scopeTaskParts(word) {
			p := scopeCleanWord(part)
			if p == "" || seen[p] || !strings.Contains(p, "/") {
				continue
			}
			if !top[strings.SplitN(p, "/", 2)[0]] {
				continue
			}
			seen[p] = true
			switch exists := scopePathExists(repo, p); {
			case exists && !scopeIn(scope, p):
				out = append(out, fmt.Sprintf("scope: the task names %s, outside --scope (fine if only read)", p))
			case !exists && !scopeUnder(newPaths, p):
				out = append(out, fmt.Sprintf("scope: the task names %s, which does not exist and is not in --new", p))
			}
		}
	}
	if len(out) > scopeMaxWarningLines {
		rest := len(out) - scopeMaxWarningLines
		out = append(out[:scopeMaxWarningLines], fmt.Sprintf("(+%d more)", rest))
	}
	return out
}

// scopeTaskParts splits one task word into the path parts the named-path scan
// checks. A --scope or --new flag in any accepted form yields its comma list;
// any other word that starts with a dash stays whole, so a flag listing paths
// is never comma-split; every other word splits on commas.
func scopeTaskParts(word string) []string {
	probe := strings.TrimLeft(word, "`\"'([{")
	for _, prefix := range []string{"--scope=", "-scope=", "--new=", "-new="} {
		if rest, ok := strings.CutPrefix(probe, prefix); ok {
			return strings.Split(rest, ",")
		}
	}
	if strings.HasPrefix(probe, "-") {
		return []string{word}
	}
	return strings.Split(word, ",")
}

// scopeTopDirs is the set of top-level directory names in the repository.
func scopeTopDirs(repo string) map[string]bool {
	top := map[string]bool{}
	entries, err := os.ReadDir(repo)
	if err != nil {
		return top
	}
	for _, e := range entries {
		if e.IsDir() {
			top[e.Name()] = true
		}
	}
	return top
}

// scopeCleanWord strips surrounding punctuation and a trailing :line, :line:col
// or :line-line suffix.
func scopeCleanWord(w string) string {
	const cut = "`\"'()[]{},.;:!?"
	w = strings.Trim(w, cut)
	w = scopeLineSuffix.ReplaceAllString(w, "")
	return strings.Trim(w, cut)
}
