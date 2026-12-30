// Package liveness is the per-user cache of Claude profile answers: v1's
// lane-liveness.json (quota_lib.py:364-442) moved under ~/.anjir2 (design A2).
// One entry per Claude login is kept, so a launch reads the answer of a 6 hour
// old profile GET instead of paying another one. Nothing here prints, logs or
// seeks a token: an entry is a verdict and a reason only.
package liveness

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// maxFile is the largest liveness file Load and Put accept, the cap every quota
// reader uses for a body (httpget's maxBody).
const maxFile = 1 << 20

// maxCheckedAt is 9999-12-31T23:59:59Z in epoch seconds: the last second an
// entry may name.
const maxCheckedAt = 253402300799

// lockPoll is the pause between two tries for the lock.
const lockPoll = 10 * time.Millisecond

// lockWait is how long Put keeps trying for the lock before it gives up. It is
// a package variable so a test can shorten it: v1's flock waits without bound
// (quota_lib.py:429), and an unbounded wait inside a launch's quota read would
// let a stopped process hold the launch.
var lockWait = 2 * time.Second

// errLockBusy is what Put returns when another process held the lock for
// longer than lockWait. Nothing is written.
var errLockBusy = errors.New("liveness: lock busy")

// Path returns the liveness file under home. The file is per user, like
// quota.toml (quota.SettingsPath).
func Path(home string) string {
	return filepath.Join(home, ".anjir2", "lane-liveness.json")
}

// Entry is one cached answer: whether the profile behind a key is usable, the
// reason the reader gave, when it was read, and the profile's plan and
// organization names.
type Entry struct {
	Usable    bool
	Reason    string
	CheckedAt time.Time
	Plan      string
	Org       string
}

// diskEntry is the on-disk form of one entry, in v1's key order
// ({**verdict, "checked_at": int(clock())}, quota_lib.py:460).
type diskEntry struct {
	Usable    bool   `json:"usable"`
	Reason    string `json:"reason"`
	CheckedAt int64  `json:"checked_at"`
	Plan      string `json:"plan,omitempty"`
	Org       string `json:"org,omitempty"`
}

// Load returns the valid entries of the liveness file at path. It never returns
// an error and never fails a caller: a missing, unreadable, too large or
// corrupt file, and a JSON value that is not an object, all give an empty map
// (v1 read_liveness, quota_lib.py:402-410). An entry of another shape is left
// out of the map and kept in the file for the next Put.
func Load(path string) map[string]Entry {
	out := map[string]Entry{}
	obj, ok := ReadObject(path)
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

// ReadObject reads path as a JSON object of raw values, capped at maxFile
// bytes. ok is false for every file that does not hold one: missing, unreadable,
// too large or not a JSON object.
func ReadObject(path string) (map[string]json.RawMessage, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil || len(data) > maxFile {
		return nil, false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil || obj == nil {
		return nil, false
	}
	return obj, true
}

// parseEntry reads one entry. It holds only when the value is an object with a
// usable JSON bool, a reason JSON string and a checked_at JSON number in
// [0, maxCheckedAt] (v1's entry checks, quota_lib.py:452-455). A float keeps
// its whole seconds: v1 accepts a float and reads it back as an int.
func parseEntry(raw json.RawMessage) (Entry, bool) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return Entry{}, false
	}
	var e Entry
	usable, ok := field(fields, "usable").(bool)
	if !ok {
		return Entry{}, false
	}
	e.Usable = usable
	reason, ok := field(fields, "reason").(string)
	if !ok {
		return Entry{}, false
	}
	e.Reason = reason
	secs, ok := field(fields, "checked_at").(float64)
	if !ok || secs < 0 || secs > maxCheckedAt {
		return Entry{}, false
	}
	e.CheckedAt = time.Unix(int64(secs), 0).UTC()
	// plan and org are optional: an entry written before them, or with a value
	// that is not a string, is still valid and has none.
	e.Plan, _ = field(fields, "plan").(string)
	e.Org, _ = field(fields, "org").(string)
	return e, true
}

// field decodes one value of an entry into its general form, so a JSON null, a
// bool, a string and a number stay apart. A missing key is nil.
func field(fields map[string]json.RawMessage, name string) any {
	raw, ok := fields[name]
	if !ok {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

// Update takes the exclusive lock on <path>.lock, re-reads the JSON object at
// path, calls change with it and writes the object back through a temp file in
// the same directory. A missing, unreadable, too large or non-object file starts
// as an empty object. change may return an error to stop without writing.
func Update(path string, change func(obj map[string]json.RawMessage) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	defer lock.Close()
	if err := lockFile(lock); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	obj, ok := ReadObject(path)
	if !ok {
		obj = map[string]json.RawMessage{}
	}
	if err := change(obj); err != nil {
		return err
	}
	data, err := json.Marshal(obj)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := writeAtomically(dir, path, data); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// Put sets the entry of key in the liveness file at path and keeps every other
// top-level value as it was, valid or not (v1 write_liveness_entry,
// quota_lib.py:413-442). It takes the exclusive lock on <path>.lock, re-reads
// the file, and replaces it through a temp file in the same directory, so a
// crash leaves the old file whole.
func Put(path, key string, e Entry) error {
	return Update(path, func(obj map[string]json.RawMessage) error {
		value, err := json.Marshal(diskEntry{Usable: e.Usable, Reason: e.Reason, CheckedAt: e.CheckedAt.Unix(), Plan: e.Plan, Org: e.Org})
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		obj[key] = value
		return nil
	})
}

// writeAtomically writes data to a temp file in dir and renames it onto path,
// so a reader sees the old file or the new one, never a torn one. A temp file
// left by a failed write is removed.
func writeAtomically(dir, path string, data []byte) error {
	tmp, err := os.CreateTemp(dir, ".lane-liveness.*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// lockFile takes the exclusive lock on f, trying every lockPoll until it holds
// it or lockWait has passed. Past lockWait it returns errLockBusy and the
// caller writes nothing, which v1 does for a failed write (quota_lib.py:436).
// Closing f releases the lock.
func lockFile(f *os.File) error {
	deadline := time.Now().Add(lockWait)
	for {
		locked, err := tryLock(f)
		if err != nil {
			return err
		}
		if locked {
			return nil
		}
		if time.Now().After(deadline) {
			return errLockBusy
		}
		time.Sleep(lockPoll)
	}
}
