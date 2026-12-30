package openai

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// maxRolloutFiles is how many of the newest rollouts v1 reads at most
// (codex_rollout_machine).
const maxRolloutFiles = 20

// rolloutWindows is v1's key order and default length in minutes for the
// windows inside a rollout's rate_limits.
var rolloutWindows = []struct {
	key     string
	minutes int
}{
	{"primary", 300},
	{"secondary", 10080},
}

// ReadRollout reads the Codex CLI's newest usable rollout under sessions and
// returns its windows with the file's mtime in whole seconds, UTC. The rollout
// is the CLI's own record, so only a codex lane may fall back to it. A file
// with a shape error is remembered and the next file is tried; no file with
// windows leaves the last such error, or a plain "no codex rollout" error.
func ReadRollout(sessions string) ([]Window, time.Time, error) {
	var last error
	for _, f := range newestRollouts(sessions) {
		windows, err := rolloutWindowsIn(f.path)
		if err != nil {
			last = err
			continue
		}
		if len(windows) == 0 {
			continue
		}
		return windows, f.mod.UTC().Truncate(time.Second), nil
	}
	if last != nil {
		return nil, time.Time{}, last
	}
	return nil, time.Time{}, errors.New("no codex rollout with rate_limits")
}

// rolloutFile is one rollout file with the mtime it is ordered by.
type rolloutFile struct {
	path string
	mod  time.Time
}

// newestRollouts lists the rollout files newest mtime first, ties by path, at
// most maxRolloutFiles of them. A stat error counts as mtime 0.
func newestRollouts(sessions string) []rolloutFile {
	paths, err := filepath.Glob(filepath.Join(sessions, "*", "*", "*", "rollout-*.jsonl"))
	if err != nil {
		return nil
	}
	files := make([]rolloutFile, 0, len(paths))
	for _, p := range paths {
		f := rolloutFile{path: p}
		if fi, err := os.Stat(p); err == nil {
			f.mod = fi.ModTime()
		}
		files = append(files, f)
	}
	sort.Slice(files, func(i, j int) bool {
		if !files[i].mod.Equal(files[j].mod) {
			return files[i].mod.After(files[j].mod)
		}
		return files[i].path < files[j].path
	})
	if len(files) > maxRolloutFiles {
		files = files[:maxRolloutFiles]
	}
	return files
}

// rolloutWindowsIn returns one file's windows. A nil slice with a nil error
// means the file is skipped: it has no usable rate_limits record, or one of its
// window lengths is not a JSON number (v1's ValueError path).
func rolloutWindowsIn(path string) ([]Window, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil
	}
	defer f.Close()
	limits, err := lastRateLimits(f)
	if err != nil || limits == nil {
		return nil, nil
	}
	return windowsFromRollout(limits)
}

// lastRateLimits returns the last payload.rate_limits object holding primary in
// a rollout file, or nil when the file has none.
func lastRateLimits(r io.Reader) (map[string]json.RawMessage, error) {
	br := bufio.NewReader(r)
	var last map[string]json.RawMessage
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 && bytes.Contains(line, []byte(`"rate_limits"`)) {
			if limits := rateLimitsOf(line); limits != nil {
				last = limits
			}
		}
		if errors.Is(err, io.EOF) {
			return last, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// rateLimitsOf decodes one rollout line and returns its payload.rate_limits
// when that is an object holding primary.
func rateLimitsOf(line []byte) map[string]json.RawMessage {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(line, &top); err != nil || top == nil {
		return nil
	}
	var payload map[string]json.RawMessage
	if err := objectAt(top, "payload", &payload); err != nil || payload == nil {
		return nil
	}
	var limits map[string]json.RawMessage
	if err := objectAt(payload, "rate_limits", &limits); err != nil || limits == nil {
		return nil
	}
	if _, ok := limits["primary"]; !ok {
		return nil
	}
	return limits
}

// windowsFromRollout turns one rate_limits object into windows. A window that
// is JSON null is skipped, as a missing key is. Any other value that is not an
// object, or a measurement the read cannot trust, fails the file.
func windowsFromRollout(limits map[string]json.RawMessage) ([]Window, error) {
	out := make([]Window, 0, len(rolloutWindows))
	for _, rw := range rolloutWindows {
		raw, ok := limits[rw.key]
		if !ok {
			continue
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			return nil, shapeError("rollout window is not an object")
		}
		if fields == nil {
			continue
		}
		minutes, ok := rolloutMinutes(fields["window_minutes"], rw.minutes)
		if !ok {
			return nil, nil
		}
		pct, err := rolloutUsedPercent(fields["used_percent"])
		if err != nil {
			return nil, err
		}
		resets, err := rolloutResets(fields["resets_at"])
		if err != nil {
			return nil, err
		}
		out = append(out, Window{Name: rolloutName(minutes), UsedPct: pct, Resets: resets})
	}
	return out, nil
}

// rolloutMinutes returns a window's length: an absent, null, 0 or false value
// takes the default, a JSON number is truncated to int, and any other value
// makes the file unusable.
func rolloutMinutes(raw json.RawMessage, def int) (int, bool) {
	if len(raw) == 0 {
		return def, true
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, false
	}
	switch x := v.(type) {
	case nil:
		return def, true
	case bool:
		if !x {
			return def, true
		}
		return 0, false
	case float64:
		if x == 0 {
			return def, true
		}
		return int(x), true
	default:
		return 0, false
	}
}

// rolloutUsedPercent is the required measurement of a rollout window. openai.go's
// usedPercent carries the codex usage wording; this one carries v1's rollout one.
func rolloutUsedPercent(raw json.RawMessage) (float64, error) {
	if len(raw) == 0 {
		return 0, shapeError("rollout used_percent is missing")
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, shapeError("rollout used_percent is not a finite number")
	}
	switch x := v.(type) {
	case nil, bool:
		return 0, shapeError("rollout used_percent is missing")
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, shapeError("rollout used_percent is not a finite number")
		}
		return x, nil
	default:
		return 0, shapeError("rollout used_percent is not a finite number")
	}
}

// rolloutResets turns resets_at into a time: absent or null means no reset
// time, a JSON number is epoch seconds, and any other value is a parse failure.
func rolloutResets(raw json.RawMessage) (time.Time, error) {
	if len(raw) == 0 {
		return time.Time{}, nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return time.Time{}, shapeError("timestamp is not representable")
	}
	switch v.(type) {
	case nil:
		return time.Time{}, nil
	case float64:
		return resetAt(raw)
	default:
		return time.Time{}, shapeError("timestamp is not representable")
	}
}

// rolloutName is v1's window vocabulary: the three named lengths first, then
// win's mo/wk/d/hr divisor, else minutes.
func rolloutName(minutes int) string {
	switch minutes {
	case 300:
		return "5h"
	case 10080:
		return "1wk"
	case 43200:
		return "1mo"
	}
	for _, u := range []struct {
		size int
		unit string
	}{
		{43200, "mo"},
		{10080, "wk"},
		{1440, "d"},
		{60, "hr"},
	} {
		if minutes != 0 && minutes%u.size == 0 {
			return fmt.Sprintf("%d%s", minutes/u.size, u.unit)
		}
	}
	if minutes == 0 {
		return "?"
	}
	return fmt.Sprintf("%dmin", minutes)
}
