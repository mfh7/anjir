package usage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// LastActivity returns the newest modification time among the session files that harness harnessName keeps
// for the worktree cwd. Both supported harnesses append a line to their session file when a model call or a
// tool call finishes, so a file that stops growing while a worker is waiting means the worker makes no
// progress. A directory without session files gives the zero time and no error; a missing directory, an
// empty cwd and a harness without support are errors.
func (l Locator) LastActivity(harnessName, cwd string) (time.Time, error) {
	h, ok := harnesses[harnessName]
	if !ok {
		return time.Time{}, fmt.Errorf("usage: harness %q is not supported yet (supported: claude, pi)", harnessName)
	}
	if cwd == "" {
		return time.Time{}, errNoCwd
	}
	loc, err := l.resolve()
	if err != nil {
		return time.Time{}, err
	}
	dir, err := h.sessionDir(loc, filepath.Clean(cwd))
	if err != nil {
		return time.Time{}, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return time.Time{}, fmt.Errorf("usage: no readable %s session directory %s: %w", harnessName, dir, err)
	}
	var newest time.Time
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return time.Time{}, fmt.Errorf("usage: %w", err)
		}
		if info.ModTime().After(newest) {
			newest = info.ModTime()
		}
	}
	return newest, nil
}
