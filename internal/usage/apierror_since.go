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

// apiStartBytes bounds the read of the head of a session file, where its start time is.
const apiStartBytes = 64 << 10

// apiStartSkew is the allowance between a session's own start time and the
// time the run that started it recorded.
const apiStartSkew = 2 * time.Second

// LastAPIErrorSince applies the rule of LastAPIError to the newest session file
// that started at or after since, with apiStartSkew of allowance. A file whose
// start time is unknown, from a head without a readable timestamp, and every
// file that started earlier are skipped, so an older session of the same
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
	files, err := fittingSessionFiles(dir, harnessName, since)
	if err != nil {
		return APIError{}, false, err
	}
	var newest string
	var newestStart time.Time
	for _, f := range files {
		if newest == "" || f.start.After(newestStart) {
			newest, newestStart = f.path, f.start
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

// sessionFile is one session file that fits a run's start time.
type sessionFile struct {
	path  string
	start time.Time
}

// fittingSessionFiles lists the session files of dir that started at or after
// since, with apiStartSkew of allowance. A directory that is gone gives no
// files and a nil error; a file whose start time is unknown, and every file
// that started earlier, are skipped. A read error is returned.
func fittingSessionFiles(dir, harnessName string, since time.Time) ([]sessionFile, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("usage: no readable %s session directory %s: %w", harnessName, dir, err)
	}
	var files []sessionFile
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		start, ok, err := sessionStart(path, harnessName)
		if err != nil {
			return nil, err
		}
		if !ok || start.Add(apiStartSkew).Before(since) {
			continue
		}
		files = append(files, sessionFile{path: path, start: start})
	}
	return files, nil
}

// sessionStart reads the time a session file started: the timestamp of pi's
// session header, or of the first timestamped record of a claude file. Only the
// head of the file is read, bounded by apiStartBytes. For pi the header is line
// one, and a missing, unparsable or oversized header leaves the start unknown.
// For claude the records without a timestamp, such as its mode line, are skipped
// and the first one with a timestamp decides; a broken line before one, an
// unparsable first timestamp and a last line cut by the bound leave the start
// unknown. A file that cannot be read is an error.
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
	if harnessName == "pi" {
		line, _, ended := bytes.Cut(buf, []byte("\n"))
		if !ended && n == apiStartBytes {
			return time.Time{}, false, nil // the header is longer than the bound
		}
		var rec struct {
			Type      string `json:"type"`
			Timestamp string `json:"timestamp"`
		}
		if json.Unmarshal(line, &rec) != nil || rec.Type != "session" {
			return time.Time{}, false, nil
		}
		return recordStart(rec.Timestamp)
	}
	// A claude file opens with records that have no timestamp, the mode line
	// among them, so the start is the first record in the head that carries one.
	for rest := buf; len(rest) > 0; {
		line, tail, ended := bytes.Cut(rest, []byte("\n"))
		if !ended && n == apiStartBytes {
			return time.Time{}, false, nil // the line runs past the bound and is not read
		}
		rest = tail
		var rec struct {
			Timestamp string `json:"timestamp"`
		}
		if json.Unmarshal(line, &rec) != nil {
			return time.Time{}, false, nil // a broken line fails closed
		}
		if rec.Timestamp == "" {
			continue
		}
		return recordStart(rec.Timestamp)
	}
	return time.Time{}, false, nil // no timestamp in the head
}

// recordStart parses a record's timestamp; an unparsable one leaves the session
// start unknown.
func recordStart(ts string) (time.Time, bool, error) {
	t, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Time{}, false, nil
	}
	return t, true, nil
}
