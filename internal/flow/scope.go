package flow

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
)

// ParseScope turns a comma-separated --scope value into a task's path scope.
// An empty value means no limit and returns nil. Each entry is a path relative
// to the repository root, with forward slashes: a file, or a directory with or
// without a trailing slash. Entries are cleaned and validated.
func ParseScope(s string) ([]string, error) {
	if s == "" {
		return nil, nil
	}
	var scope []string
	for e := range strings.SplitSeq(s, ",") {
		scope = append(scope, strings.TrimSpace(e))
	}
	if err := validateScope(scope); err != nil {
		return nil, err
	}
	for i, p := range scope {
		scope[i] = path.Clean(p)
	}
	return scope, nil
}

// validateScope rejects a raw entry that is empty, absolute, contains a ".."
// segment, or names the whole repository ("." or "./"). It runs on parsed input
// and on Request.Scope before any side effect; the ".." check sees the entry
// before path.Clean could fold it away.
func validateScope(scope []string) error {
	for _, p := range scope {
		switch {
		case p == "":
			return errors.New("flow: scope has an empty path")
		case strings.Contains(p, "\\"):
			return fmt.Errorf("flow: scope path %q contains a backslash; use forward slashes relative to the repository root", p)
		case len(p) >= 2 && p[1] == ':' && (p[0] >= 'a' && p[0] <= 'z' || p[0] >= 'A' && p[0] <= 'Z'):
			return fmt.Errorf("flow: scope path %q is drive-qualified; use a path relative to the repository root", p)
		case strings.HasPrefix(p, "/"):
			return fmt.Errorf("flow: scope path %q is absolute; use a path relative to the repository root", p)
		case slices.Contains(strings.Split(p, "/"), ".."):
			return fmt.Errorf("flow: scope path %q contains ..", p)
		case path.Clean(p) == ".":
			return fmt.Errorf("flow: scope path %q names the whole repository; leave the scope out for no limit", p)
		}
	}
	return nil
}

// inScope reports whether the repository-relative file lies inside scope: it
// equals an entry, or sits under a directory entry at a path boundary, so
// "frontend" does not hold "frontend-evil/x". An empty scope holds every path.
func inScope(scope []string, file string) bool {
	if len(scope) == 0 {
		return true
	}
	for _, s := range scope {
		dir := path.Clean(s)
		if file == dir || strings.HasPrefix(file, dir+"/") {
			return true
		}
	}
	return false
}

// Reserved is a set of path globs that belong to another write seat, such as
// the documents of the doc-writer. A run in a different writer seat never
// changes them, whatever its scope says.
type Reserved struct {
	Seat  string
	Globs []string
}

// reviewTests splits off the existing test files the reviewer judges; the rest,
// including a new, deleted or renamed file, stops the task. Empty globs match nothing.
func reviewTests(off, held, modified, globs []string) (tests, rest []string) {
	for _, f := range off {
		if config.PathsMatch(globs, []string{f}) && !slices.Contains(held, f) && slices.Contains(modified, f) {
			tests = append(tests, f)
			continue
		}
		rest = append(rest, f)
	}
	return tests, rest
}

// offLimits returns the changed paths a task may not change, in order: the
// paths outside scope and the paths inside the globs of a reserved seat. It
// also returns the reserved subset and the seats that own it, so the error can
// say why a path inside the scope is refused.
func offLimits(scope []string, reserved []Reserved, changed []string) (off, held, owners []string) {
	for _, f := range changed {
		bad := !inScope(scope, f)
		for _, r := range reserved {
			if config.PathsMatch(r.Globs, []string{f}) {
				bad = true
				if !slices.Contains(held, f) {
					held = append(held, f)
				}
				if !slices.Contains(owners, r.Seat) {
					owners = append(owners, r.Seat)
				}
			}
		}
		if bad {
			off = append(off, f)
		}
	}
	return off, held, owners
}
