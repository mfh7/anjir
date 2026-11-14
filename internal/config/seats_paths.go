package config

import (
	"errors"
	"path"
	"strings"
)

// checkGlob refuses a seat path glob that is absolute, holds a ".." segment or
// a backslash, is empty, or is not a valid path.Match pattern.
func checkGlob(g string) error {
	if g == "" {
		return errors.New("a path glob is empty")
	}
	if strings.HasPrefix(g, "/") || strings.Contains(g, `\`) {
		return errors.New("a path glob is a relative path with slashes")
	}
	for _, s := range strings.Split(g, "/") {
		if s == ".." {
			return errors.New(`a path glob has no ".." segment`)
		}
		if _, err := path.Match(s, ""); err != nil {
			return err
		}
	}
	return nil
}

// PathsMatch reports whether every scope entry lies inside the globs. Paths
// are repository-relative and use slashes. A glob segment matches as
// path.Match does, and a "**" segment matches zero or more segments. A scope
// entry "d/" counts as "d/**": it lies inside a glob "p/**" when d is p or
// starts with "p/". An empty scope matches nothing.
func PathsMatch(globs, scope []string) bool {
	if len(scope) == 0 || len(globs) == 0 {
		return false
	}
	for _, e := range scope {
		if !entryMatches(globs, e) {
			return false
		}
	}
	return true
}

// entryMatches reports whether one scope entry lies inside one of the globs.
func entryMatches(globs []string, entry string) bool {
	entry = strings.TrimPrefix(entry, "./")
	dir := strings.HasSuffix(entry, "/")
	segs := splitSegs(strings.TrimSuffix(entry, "/"))
	for _, g := range globs {
		gs := splitSegs(g)
		if dir {
			if dirInside(gs, segs) {
				return true
			}
		} else if matchSegs(gs, segs) {
			return true
		}
	}
	return false
}

// splitSegs splits a slash path into its segments.
func splitSegs(p string) []string {
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

// dirInside reports whether every path under the directory dir lies inside
// the glob, that is whether dir/** is covered by it.
func dirInside(glob, dir []string) bool {
	return covers(glob, append(append([]string(nil), dir...), "**"))
}

// covers reports whether every path that the pattern sub matches, a literal
// directory path ending in "**", also matches the glob. A "**" of the glob
// either swallows the next literal segment of sub or matches none.
func covers(glob, sub []string) bool {
	if len(sub) == 1 {
		return len(glob) == 1 && glob[0] == "**"
	}
	if len(glob) == 0 {
		return false
	}
	if glob[0] == "**" {
		return covers(glob, sub[1:]) || covers(glob[1:], sub)
	}
	ok, err := path.Match(glob[0], sub[0])
	return err == nil && ok && covers(glob[1:], sub[1:])
}

// matchSegs matches name against pat segment by segment.
func matchSegs(pat, name []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			for i := 0; i <= len(name); i++ {
				if matchSegs(pat[1:], name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		if ok, err := path.Match(pat[0], name[0]); err != nil || !ok {
			return false
		}
		pat, name = pat[1:], name[1:]
	}
	return len(name) == 0
}

// SeatsForScope lists the write seats whose paths cover every scope entry, in
// SeatNames order. A seat without paths never matches, and neither does an
// empty scope.
func (p Project) SeatsForScope(scope []string) []string {
	var names []string
	for _, name := range p.SeatNames() {
		s, _ := p.Seat(name)
		if s.Does == DoesWrite && PathsMatch(s.Paths, scope) {
			names = append(names, name)
		}
	}
	return names
}
