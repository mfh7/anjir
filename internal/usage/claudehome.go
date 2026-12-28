package usage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// findClaudeSessionDir finds the session directory of a Claude Code writer for cwd. The worktree path is
// unique per task, so the project folder name is unambiguous: the first home that holds it wins. The homes
// are, in order: the writer home setting, the Claude home of this process (ClaudeDir), Home/.claude, then
// every directory Home/.claude*. When several of the last group hold the folder, the one whose folder holds
// the newest file wins. A home without the folder is skipped.
func findClaudeSessionDir(loc Locator, cwd string) (string, error) {
	homes, fixed := claudeHomes(loc)
	var tried []string
	var firstErr error
	var best string
	var bestTime time.Time
	for i, h := range homes {
		dir := claudeSessionDir(Locator{ClaudeDir: h}, cwd)
		tried = append(tried, dir)
		info, err := os.Stat(dir)
		if err == nil && !info.IsDir() {
			err = fmt.Errorf("not a directory")
		}
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if i < fixed {
			return dir, nil
		}
		if t := newestFile(dir); best == "" || t.After(bestTime) {
			best, bestTime = dir, t
		}
	}
	if best != "" {
		return best, nil
	}
	if len(tried) == 0 {
		return "", fmt.Errorf("usage: no readable claude session directory: no claude home found")
	}
	return "", fmt.Errorf("usage: no readable claude session directory %s: %w; candidates tried: %s", tried[0], firstErr, strings.Join(tried, ", "))
}

// claudeHomes lists the Claude homes to search, in the order findClaudeSessionDir names. The first fixed of
// them come before the directories the glob finds.
func claudeHomes(loc Locator) (homes []string, fixed int) {
	seen := map[string]bool{}
	add := func(h string) {
		if h == "" {
			return
		}
		h = filepath.Clean(h)
		if !seen[h] {
			seen[h] = true
			homes = append(homes, h)
		}
	}
	add(loc.WriterHome)
	add(loc.ClaudeDir)
	add(filepath.Join(loc.Home, ".claude"))
	fixed = len(homes)
	if matches, err := filepath.Glob(filepath.Join(globEscape(loc.Home), ".claude*")); err == nil {
		for _, m := range matches {
			if info, err := os.Stat(m); err == nil && info.IsDir() {
				add(m)
			}
		}
	}
	return homes, fixed
}

// globEscape escapes the glob metacharacters of a directory name.
func globEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(s)
}

// newestFile is the newest modification time of the files directly in dir; zero when there are none.
func newestFile(dir string) time.Time {
	var newest time.Time
	entries, err := os.ReadDir(dir)
	if err != nil {
		return newest
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().After(newest) {
			newest = info.ModTime()
		}
	}
	return newest
}
