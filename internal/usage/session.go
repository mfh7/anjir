package usage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// SessionAPIError applies the rule of LastAPIError to the one session of the
// worktree cwd that was started with the id session. No file of that session
// gives ok false with a nil error; another session's file is never read.
func (l Locator) SessionAPIError(harnessName, cwd, session string) (APIError, bool, error) {
	path, _, err := l.sessionFile(harnessName, cwd, session)
	if err != nil || path == "" {
		return APIError{}, false, err
	}
	if harnessName == "pi" {
		return lastPiAPIErrorInFile(path)
	}
	return LastAPIErrorInFile(path)
}

// SessionActivity returns the modification time of the file of the session that
// was started with the id session; ok is false when there is no such file.
func (l Locator) SessionActivity(harnessName, cwd, session string) (at time.Time, ok bool, err error) {
	path, at, err := l.sessionFile(harnessName, cwd, session)
	return at, path != "", err
}

// sessionFile finds the file of a session by its id, which the harness puts in
// the file name: <id>.jsonl for claude, <time>_<id>.jsonl for pi. Every Claude
// home is searched, since only the right one holds the id. An empty path means
// there is no such file.
func (l Locator) sessionFile(harnessName, cwd, session string) (path string, at time.Time, err error) {
	if cwd == "" {
		return "", at, errNoCwd
	}
	if session == "" {
		return "", at, errors.New("usage: no session id")
	}
	loc, err := l.resolve()
	if err != nil {
		return "", at, err
	}
	cwd = filepath.Clean(cwd)
	var paths []string
	var piErr error
	switch harnessName {
	case "claude":
		homes, _ := claudeHomes(loc)
		for _, h := range homes {
			paths = append(paths, filepath.Join(claudeSessionDir(Locator{ClaudeDir: h}, cwd), session+".jsonl"))
		}
	case "pi":
		for _, dir := range piSessionDirs(loc, cwd) {
			entries, err := os.ReadDir(dir)
			if err != nil {
				if !errors.Is(err, fs.ErrNotExist) && piErr == nil {
					piErr = fmt.Errorf("usage: no readable pi session directory %s: %w", dir, err)
				}
				continue
			}
			for _, e := range entries {
				if strings.HasSuffix(e.Name(), "_"+session+".jsonl") {
					paths = append(paths, filepath.Join(dir, e.Name()))
				}
			}
		}
	default:
		return "", at, fmt.Errorf("usage: sessions of harness %q: not supported (supported: claude, pi)", harnessName)
	}
	for _, p := range paths {
		info, err := os.Stat(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", at, fmt.Errorf("usage: %w", err)
		}
		return p, info.ModTime(), nil
	}
	if piErr != nil {
		return "", at, piErr
	}
	return "", at, nil
}

// piSessionDirs lists the Pi session directories to search for cwd: the
// profile PI_CODING_AGENT_DIR names when set, then the default profile, without
// duplicates.
func piSessionDirs(loc Locator, cwd string) []string {
	defaultDir := piSessionDir(loc, cwd)
	agentDir := os.Getenv("PI_CODING_AGENT_DIR")
	if agentDir == "" {
		return []string{defaultDir}
	}
	base := filepath.Join(loc.Home, ".pi", "agent")
	rel, err := filepath.Rel(base, defaultDir)
	if err != nil {
		return []string{defaultDir}
	}
	envDir := filepath.Join(expandPiTilde(loc.Home, agentDir), rel)
	if envDir == filepath.Clean(defaultDir) {
		return []string{envDir}
	}
	return []string{envDir, defaultDir}
}

// expandPiTilde expands the leading ~ of a Pi directory setting as Pi does.
func expandPiTilde(home, path string) string {
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") || runtime.GOOS == "windows" && strings.HasPrefix(path, `~\`) {
		return filepath.Join(home, path[2:])
	}
	return filepath.Clean(path)
}
