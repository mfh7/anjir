package usage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// apiStartBytes bounds the read of a session file's first line.
const apiStartBytes = 64 << 10

// apiStartSkew is the allowance between a session's own start time and the
// time the run that started it recorded.
const apiStartSkew = 2 * time.Second

// LastAPIErrorSince applies the rule of LastAPIError to the newest session file
// that started at or after since, with apiStartSkew of allowance. A file whose
// start time is unknown, from a missing, unparsable or oversized first line, and
// every file that started earlier are skipped, so an older session of the same
// worktree, such as the writer's, never counts. No such file gives ok false with
// a nil error; the errors are those of LastAPIError.
func (l Locator) LastAPIErrorSince(harnessName, cwd string, since time.Time) (APIError, bool, error) {
	switch harnessName {
	case "claude", "pi":
	default:
		return APIError{}, false, fmt.Errorf("usage: api errors of harness %q: not supported (supported: claude, pi)", harnessName)
	}
	if cwd == "" {
		return APIError{}, false, errNoCwd
	}
	loc, err := l.resolve()
	if err != nil {
		return APIError{}, false, err
	}
	dir, err := harnesses[harnessName].sessionDir(loc, filepath.Clean(cwd))
	if errors.Is(err, fs.ErrNotExist) {
		return APIError{}, false, nil // no session directory yet
	}
	if err != nil {
		return APIError{}, false, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return APIError{}, false, nil
	}
	if err != nil {
		return APIError{}, false, fmt.Errorf("usage: no readable %s session directory %s: %w", harnessName, dir, err)
	}
	var newest string
	var newestStart time.Time
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		start, ok, err := sessionStart(path, harnessName)
		if err != nil {
			return APIError{}, false, err
		}
		if !ok || start.Add(apiStartSkew).Before(since) {
			continue
		}
		if newest == "" || start.After(newestStart) {
			newest, newestStart = path, start
		}
	}
	if newest == "" {
		return APIError{}, false, nil // no session of this run yet
	}
	if harnessName == "pi" {
		return lastPiAPIErrorInFile(newest)
	}
	return LastAPIErrorInFile(newest)
}

// sessionStart reads the time a session file started: the timestamp of pi's
// session header, or of the first record of a claude file. Only the first line
// is read, bounded by apiStartBytes; a missing, unparsable or oversized first
// line leaves the start unknown. A file that cannot be read is an error.
func sessionStart(path, harnessName string) (time.Time, bool, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("usage: %w", err)
	}
	defer f.Close()
	buf := make([]byte, apiStartBytes)
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return time.Time{}, false, fmt.Errorf("usage: %w", err)
	}
	buf = buf[:n]
	line, _, ended := bytes.Cut(buf, []byte("\n"))
	if !ended && n == apiStartBytes {
		return time.Time{}, false, nil // the first line is longer than the bound
	}
	var rec struct {
		Type      string `json:"type"`
		Timestamp string `json:"timestamp"`
	}
	if json.Unmarshal(line, &rec) != nil {
		return time.Time{}, false, nil
	}
	if harnessName == "pi" && rec.Type != "session" {
		return time.Time{}, false, nil
	}
	t, err := time.Parse(time.RFC3339Nano, rec.Timestamp)
	if err != nil {
		return time.Time{}, false, nil
	}
	return t, true, nil
}
