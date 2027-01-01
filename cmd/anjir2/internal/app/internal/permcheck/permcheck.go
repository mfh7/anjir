// Package permcheck decides whether a shell command may be allowed by a
// repository's [permissions] list. It runs and writes nothing.
package permcheck

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/config"
)

// Paths are the roots a path may lie in, the absolute working folder Cwd, and
// Ignored for a resolved path below a root.
type Paths struct {
	Repo, Worktree, Cwd string
	Ignored             func(root, path string) (bool, error)
}

// Check reports nil when allow permits command, and otherwise an error naming
// the refused word and the reason. The working folder is checked first.
func Check(command string, allow []config.PermissionAllow, p Paths) error {
	if len(allow) == 0 {
		return errors.New("no command is allowed: [[permissions.allow]] in .anjir2/project.toml is empty")
	}
	r, err := checkCwd(p)
	if err != nil {
		return err
	}
	words, err := parseWords(command)
	if err != nil {
		return err
	}
	entry, used, err := matchEntry(words, allow)
	if err != nil {
		return err
	}
	for _, w := range words[used:] {
		if err := checkWord(w.text, entry, r); err != nil {
			return err
		}
	}
	return nil
}

// checkCwd checks the working folder and returns p with its roots and folder
// resolved.
func checkCwd(p Paths) (Paths, error) {
	fail := func(format string, args ...any) (Paths, error) {
		return Paths{}, fmt.Errorf("working folder %q: "+format, append([]any{p.Cwd}, args...)...)
	}
	if p.Cwd == "" {
		return fail("empty")
	}
	if !filepath.IsAbs(p.Cwd) {
		return fail("not absolute")
	}
	var roots [2]string
	for i, in := range []string{p.Repo, p.Worktree} {
		r, err := filepath.EvalSymlinks(in)
		if err != nil || in == "" {
			return fail("%s root %q cannot be resolved: %v", []string{"repository", "worktree"}[i], in, err)
		}
		roots[i] = r
	}
	cwd, err := filepath.EvalSymlinks(p.Cwd)
	if err != nil {
		return fail("cannot be resolved: %v", err)
	}
	if info, err := os.Stat(cwd); err != nil || !info.IsDir() {
		return fail("not a folder")
	}
	root, rel, ok := rootOf(roots, cwd)
	if !ok {
		return fail("lies outside the repository and worktree")
	}
	if windows && reparsePart(root, rel) != "" {
		return fail("passes through a junction or other reparse point")
	}
	if hasGitPart(rel) {
		return fail("lies below .git")
	}
	if p.Ignored != nil {
		ign, err := p.Ignored(root, cwd)
		if err != nil {
			return fail("ignored check failed: %v", err)
		}
		if ign {
			return fail("is ignored")
		}
	}
	return Paths{roots[0], roots[1], cwd, p.Ignored}, nil
}

type word struct {
	text   string
	quoted bool
}

// parseWords splits command at spaces outside quotes and refuses bad characters.
func parseWords(command string) ([]word, error) {
	var out []word
	for i := 0; i < len(command); {
		for i < len(command) && command[i] == ' ' {
			i++
		}
		if i == len(command) {
			break
		}
		start, quote := i, byte(0)
		for i < len(command) {
			c := command[i]
			if quote == 0 && c == ' ' {
				break
			}
			i++
			if quote != 0 {
				if c == quote {
					quote = 0
				}
			} else if c == '\'' || c == '"' {
				quote = c
			}
		}
		raw := command[start:i]
		if quote != 0 {
			return nil, wordErr(raw, "unclosed quote")
		}
		if !utf8.ValidString(raw) {
			return nil, wordErr(raw, "invalid UTF-8")
		}
		var b strings.Builder
		quoted := false
		var q rune
		for _, r := range raw {
			switch {
			case unicode.IsControl(r):
				return nil, wordErr(raw, "control character %q is refused", r)
			case q == 0 && (r == '\'' || r == '"'):
				q, quoted = r, true
			case r == q:
				q = 0
			case q == 0 && strings.ContainsRune(";&|<>$`\\(){}*?[]#!", r):
				return nil, wordErr(raw, "character %q is refused outside quotes", r)
			case q == '"' && strings.ContainsRune("$`\\!", r):
				return nil, wordErr(raw, "character %q is refused inside double quotes", r)
			case q == 0 && b.Len() == 0 && (r == '~' || r == '='):
				return nil, wordErr(raw, "character %q at the start of a word is refused", r)
			default:
				b.WriteRune(r)
			}
		}
		out = append(out, word{b.String(), quoted})
	}
	return out, nil
}

// matchEntry returns the allow entry whose command matches the first words and
// how many words it used, or an error naming the refused first words.
func matchEntry(words []word, allow []config.PermissionAllow) (config.PermissionAllow, int, error) {
	best, bestLen, quoted := config.PermissionAllow{}, 0, ""
	for _, e := range allow {
		ew := strings.Split(e.Command, " ")
		ok := len(ew) <= len(words)
		for i := 0; ok && i < len(ew); i++ {
			switch {
			case words[i].text != ew[i]:
				ok = false
			case words[i].quoted:
				ok, quoted = false, words[i].text
			}
		}
		if ok && len(ew) > bestLen {
			best, bestLen = e, len(ew)
		}
	}
	if bestLen > 0 {
		return best, bestLen, nil
	}
	if quoted != "" {
		return config.PermissionAllow{}, 0, wordErr(quoted, "a command word may not be quoted")
	}
	var first []string
	for i := 0; i < len(words) && i < 2; i++ {
		first = append(first, words[i].text)
	}
	return config.PermissionAllow{}, 0, fmt.Errorf("command %q: the first two words match no entry in [permissions].allow", strings.Join(first, " "))
}

// checkWord checks one word after the command: an option against the entry's
// list and its argument as a path, or a path word.
func checkWord(text string, entry config.PermissionAllow, r Paths) error {
	if !strings.HasPrefix(text, "-") {
		return checkPath(text, text, r)
	}
	if bad := badPart(text, windows); bad != "" {
		return wordErr(text, "a path part is %q", bad)
	}
	name, arg := text, ""
	if i := strings.IndexByte(text, '='); i >= 0 {
		name, arg = text[:i], text[i+1:]
	}
	if !slices.Contains(entry.Options, name) {
		return wordErr(text, "option %q is not listed for command %q", name, entry.Command)
	}
	if arg == "" {
		return nil
	}
	return checkPath(text, arg, r)
}

// checkPath refuses a bad text part, then requires a path word (absolute, or
// its first part existing below Cwd) to resolve inside Repo or Worktree.
func checkPath(word, candidate string, r Paths) error {
	if reason := pathTextReason(candidate, windows); reason != "" {
		return wordErr(word, "%s", reason)
	}
	if windows {
		candidate = winWildcardBase(candidate)
	}
	abs := candidate
	if !filepath.IsAbs(candidate) {
		rel := strings.TrimPrefix(candidate, "./")
		if rel == "" {
			rel = "."
		}
		first, _, _ := strings.Cut(rel, "/")
		if _, err := os.Lstat(filepath.Join(r.Cwd, first)); err != nil {
			return nil
		}
		abs = filepath.Join(r.Cwd, rel)
	}
	resolved, err := resolveLongest(abs)
	if err != nil {
		return wordErr(word, "link cannot be resolved: %v", err)
	}
	root, rel, ok := rootOf([2]string{r.Repo, r.Worktree}, resolved)
	if !ok {
		return wordErr(word, "resolves to %q, outside the repository and worktree", resolved)
	}
	if windows && reparsePart(root, rel) != "" {
		return wordErr(word, "resolves to %q, through a junction or other reparse point", resolved)
	}
	if hasGitPart(rel) {
		return wordErr(word, "resolves to %q, below .git", resolved)
	}
	if _, err := os.Lstat(resolved); err == nil && r.Ignored != nil {
		ign, err := r.Ignored(root, resolved)
		if err != nil {
			return wordErr(word, "ignored check of %q failed: %v", resolved, err)
		}
		if ign {
			return wordErr(word, "resolves to %q, which is ignored", resolved)
		}
	}
	return nil
}

// resolveLongest resolves the longest existing prefix of abs and keeps the rest.
func resolveLongest(abs string) (string, error) {
	abs = filepath.Clean(abs)
	for cur := abs; ; cur = filepath.Dir(cur) {
		if _, err := os.Lstat(cur); err == nil {
			r, err := filepath.EvalSymlinks(cur)
			if err != nil {
				return "", err
			}
			return filepath.Join(r, strings.TrimPrefix(abs, cur)), nil
		}
		if filepath.Dir(cur) == cur {
			return "", fmt.Errorf("%q does not exist", abs)
		}
	}
}

// reparsePart returns the first existing part of rel below root whose mode is
// ModeIrregular (a junction or other reparse point), or "".
func reparsePart(root, rel string) string {
	cur := root
	for _, p := range strings.Split(filepath.ToSlash(rel), "/") {
		if p == "" || p == "." {
			continue
		}
		cur = filepath.Join(cur, p)
		info, err := os.Lstat(cur)
		if err != nil {
			return ""
		}
		if info.Mode()&os.ModeIrregular != 0 {
			return cur
		}
	}
	return ""
}

// rootOf returns the longest root that contains path and path's relative path.
func rootOf(roots [2]string, path string) (string, string, bool) {
	best, rel := "", ""
	for _, root := range roots {
		r, err := filepath.Rel(root, path)
		if err == nil && (r == "." || (r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)))) && len(root) > len(best) {
			best, rel = root, r
		}
	}
	return best, rel, best != ""
}

// hasGitPart reports whether any path part of rel is ".git".
func hasGitPart(rel string) bool {
	return slices.ContainsFunc(strings.Split(filepath.ToSlash(rel), "/"), func(p string) bool { return strings.EqualFold(p, ".git") })
}

// wordErr formats an error naming word.
func wordErr(word, format string, args ...any) error {
	return fmt.Errorf("word %q: "+format, append([]any{word}, args...)...)
}

// GitIgnored reports whether git ignores path in the repository at root.
func GitIgnored(root, path string) (bool, error) {
	err := exec.Command("git", "-C", root, "check-ignore", "-q", "--", path).Run()
	if err == nil {
		return true, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("git check-ignore %s in %s: %v", path, root, err)
}
