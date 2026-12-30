// Package usagecache is the per-user cache of Claude usage answers: one entry
// per Claude config dir in ~/.anjir2/claude-usage.json. Nothing here stores a
// token, a body, an e-mail address, an account name or an organization name.
package usagecache

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/liveness"
)

// Window is one stored usage window.
type Window struct {
	Name    string
	UsedPct float64
	Resets  time.Time
}

// Entry is one stored answer: its windows, the time of the real read and the
// time of the last HTTP 429 when one is remembered.
type Entry struct {
	ReadAt    time.Time
	LimitedAt time.Time
	Windows   []Window
}

// diskWindow is one window on disk; a zero reset time has no resets_at field.
type diskWindow struct {
	Name    string   `json:"name"`
	UsedPct *float64 `json:"used_pct"`
	Resets  *int64   `json:"resets_at,omitempty"`
}

// diskEntry is one entry on disk; zero times are left out.
type diskEntry struct {
	ReadAt    *int64       `json:"read_at,omitempty"`
	LimitedAt *int64       `json:"limited_at,omitempty"`
	Windows   []diskWindow `json:"windows,omitempty"`
}

// Path returns the usage cache file under home.
func Path(home string) string { return filepath.Join(home, ".anjir2", "claude-usage.json") }

// Load returns the valid entries of path, never an error: a bad file or entry
// is left out. Reading takes no lock.
func Load(path string) map[string]Entry {
	out := map[string]Entry{}
	obj, ok := liveness.ReadObject(path)
	if !ok {
		return out
	}
	for key, raw := range obj {
		if e, ok := parseEntry(raw); ok {
			out[key] = e
		}
	}
	return out
}

// parseEntry leaves out an entry that is not a JSON object or has a broken
// field, such as a window without a numeric used_pct.
func parseEntry(raw json.RawMessage) (Entry, bool) {
	var d diskEntry
	if b := bytes.TrimSpace(raw); len(b) == 0 || b[0] != '{' || json.Unmarshal(b, &d) != nil {
		return Entry{}, false
	}
	e := Entry{ReadAt: unixTime(d.ReadAt), LimitedAt: unixTime(d.LimitedAt)}
	for _, w := range d.Windows {
		if w.Name == "" || w.UsedPct == nil {
			return Entry{}, false
		}
		e.Windows = append(e.Windows, Window{Name: w.Name, UsedPct: *w.UsedPct, Resets: unixTime(w.Resets)})
	}
	return e, true
}

// unixTime turns an optional whole-second field into a time; nil is zero.
func unixTime(secs *int64) time.Time {
	if secs == nil {
		return time.Time{}
	}
	return time.Unix(*secs, 0).UTC()
}

// StoreAnswer writes readAt and windows for key and clears a stored 429 time.
func StoreAnswer(path, key string, readAt time.Time, windows []Window) error {
	e := Entry{ReadAt: readAt, Windows: windows}
	value, err := encodeEntry(e)
	if err != nil {
		return err
	}
	return liveness.Update(path, func(obj map[string]json.RawMessage) error {
		obj[key] = value
		return nil
	})
}

// StoreLimit records a 429 for key and keeps the stored windows and whole
// other keys; a broken existing entry is replaced by one with the 429 only.
func StoreLimit(path, key string, at time.Time) error {
	return liveness.Update(path, func(obj map[string]json.RawMessage) error {
		var e Entry
		if raw, ok := obj[key]; ok {
			if old, ok := parseEntry(raw); ok {
				e = old
			}
		}
		e.LimitedAt = at
		value, err := encodeEntry(e)
		if err != nil {
			return err
		}
		obj[key] = value
		return nil
	})
}

// encodeEntry turns an entry into its whole-second disk form.
func encodeEntry(e Entry) (json.RawMessage, error) {
	d := diskEntry{}
	if !e.ReadAt.IsZero() {
		secs := e.ReadAt.Unix()
		d.ReadAt = &secs
	}
	if !e.LimitedAt.IsZero() {
		secs := e.LimitedAt.Unix()
		d.LimitedAt = &secs
	}
	for _, w := range e.Windows {
		pct := w.UsedPct
		dw := diskWindow{Name: w.Name, UsedPct: &pct}
		if !w.Resets.IsZero() {
			secs := w.Resets.Unix()
			dw.Resets = &secs
		}
		d.Windows = append(d.Windows, dw)
	}
	data, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	return data, nil
}
