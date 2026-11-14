package flow

import "strings"

// taskBranch is the branch a task works on: t/<n>-<slug of the title>.
func taskBranch(id, title string) string {
	return "t/" + strings.TrimPrefix(id, "T-") + "-" + slug(title)
}

// slugMaxLen bounds a task's slug, so the branch name and the worktree path
// stay short however long the task title is.
const slugMaxLen = 50

// slug lowers s and replaces every run of non-alphanumeric runes with one
// hyphen, trimmed at the ends and cut to slugMaxLen; an empty result becomes
// "task".
func slug(s string) string {
	var b strings.Builder
	sep := false
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			sep = false
			continue
		}
		if !sep && b.Len() > 0 {
			b.WriteByte('-')
		}
		sep = true
	}
	if out := strings.TrimSuffix(b.String(), "-"); out != "" {
		return cutSlug(out)
	}
	return "task"
}

// cutSlug limits a slug to slugMaxLen characters, cut at the last hyphen at or
// before that position (or at slugMaxLen when the cut holds no hyphen). A slug
// holds single hyphens between alphanumeric runs, so a cut never ends in one.
func cutSlug(s string) string {
	if len(s) <= slugMaxLen {
		return s
	}
	cut := s[:slugMaxLen]
	if i := strings.LastIndexByte(cut, '-'); i >= 0 {
		return cut[:i]
	}
	return cut
}
