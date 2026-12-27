// Package diskclaim keeps the shared low-disk record of each volume: one small
// JSON file per volume naming the repository that sent its notice and its
// escalate. One full disk then sends one line instead of one line per
// repository whose watchdog sees it.
package diskclaim

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/mfh7/anjir/v2/internal/disk"
)

// KindNotice and KindEscalate are the two marks a low volume carries.
const (
	KindNotice   = "notice"
	KindEscalate = "escalate"
)

// liveWindow is how far a record's seen time may be from now in either
// direction and still count as live. Exactly liveWindow is live.
const liveWindow = 10 * time.Minute

// ErrBusy is returned by Once when another watchdog holds the lock on a
// volume's record. Nothing was sent or written; the next tick tries again.
var ErrBusy = errors.New("diskclaim: record is locked by another watchdog")

// ErrNotRecorded is returned by Once when the line went out but the record
// could not be written. The caller must not send again.
var ErrNotRecorded = errors.New("diskclaim: line sent but record not written")

// Claims is one repository's view of the shared record directory.
type Claims struct {
	dir  string
	repo string
	dev  func(string) (uint64, error)
}

// New returns the Claims of repo in dir. The device id of a path is measured on
// its nearest existing directory, because a worktrees directory no run has
// created yet still has a volume.
func New(dir, repo string) *Claims {
	return &Claims{
		dir:  dir,
		repo: repo,
		dev: func(path string) (uint64, error) {
			return disk.Device(disk.Nearest(path))
		},
	}
}

// record is the on-disk form of one volume's record.
type record struct {
	Seen     int64  `json:"seen"`
	Notice   string `json:"notice,omitempty"`
	Escalate string `json:"escalate,omitempty"`
}

// name returns the repository stored for kind, or "".
func (r record) name(kind string) string {
	if kind == KindEscalate {
		return r.Escalate
	}
	return r.Notice
}

// Once decides whether the line of kind goes out for the volumes of paths at
// now. When every volume already has a live record of kind, send is not called
// and the stored repository name is returned. Otherwise send is called while
// the locks are held and, only after send returned nil, each record is written
// in place with kind set to c.repo and seen set to now.
//
// The outcomes are: by == "" and err == nil, this call sent the line; by != "",
// that repository sent it; err != nil an error, with errors.Is(err, ErrBusy)
// for a busy lock, ErrNotRecorded when send succeeded but a write failed, and
// the error of send itself reachable through errors.Is.
func (c *Claims) Once(kind string, paths []string, now time.Time, send func() error) (by string, err error) {
	if kind != KindNotice && kind != KindEscalate {
		return "", fmt.Errorf("diskclaim: unknown kind %q", kind)
	}
	ids, err := c.deviceIDs(paths)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		if err := send(); err != nil {
			return "", fmt.Errorf("diskclaim: send: %w", err)
		}
		return "", nil
	}
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return "", fmt.Errorf("diskclaim: %w", err)
	}
	files := make([]*os.File, 0, len(ids))
	defer func() {
		for _, f := range files {
			f.Close()
		}
	}()
	recs := make([]record, len(ids))
	live := make([]bool, len(ids))
	for i, id := range ids {
		path := c.path(id)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return "", fmt.Errorf("diskclaim: %w", err)
		}
		files = append(files, f)
		locked, err := tryLock(f)
		if err != nil {
			return "", fmt.Errorf("diskclaim: %s: %w", path, err)
		}
		if !locked {
			return "", fmt.Errorf("diskclaim: %s: %w", path, ErrBusy)
		}
		recs[i], live[i] = readRecord(f, now)
	}

	allLive := true
	for i := range ids {
		if !live[i] || recs[i].name(kind) == "" {
			allLive = false
			break
		}
	}
	if allLive {
		return recs[0].name(kind), nil
	}

	if err := send(); err != nil {
		return "", fmt.Errorf("diskclaim: send: %w", err)
	}
	for i, id := range ids {
		rec := record{Seen: now.Unix()}
		if live[i] {
			if kind == KindNotice {
				rec.Escalate = recs[i].Escalate
			} else {
				rec.Notice = recs[i].Notice
			}
		}
		if kind == KindNotice {
			rec.Notice = c.repo
		} else {
			rec.Escalate = c.repo
		}
		if err := writeRecord(files[i], rec); err != nil {
			return "", fmt.Errorf("%w: %s: %w", ErrNotRecorded, c.path(id), err)
		}
	}
	return "", nil
}

// Seen moves seen forward to now for each low volume whose record exists, holds
// a sender for at least one kind and is not older than liveWindow. A dead
// record stays dead, and Seen never creates the directory or a file. A busy
// lock is skipped and is not an error.
func (c *Claims) Seen(paths []string, now time.Time) error {
	ids, err := c.deviceIDs(paths)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := c.seenOne(id, now); err != nil {
			return err
		}
	}
	return nil
}

// seenOne moves the seen time of one volume's record forward to now. A missing
// or busy record is skipped; the lock is never waited for.
func (c *Claims) seenOne(id uint64, now time.Time) error {
	path := c.path(id)
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("diskclaim: %s: %w", path, err)
	}
	defer f.Close()
	locked, err := tryLock(f)
	if err != nil {
		return fmt.Errorf("diskclaim: %s: %w", path, err)
	}
	if !locked {
		return nil
	}
	rec, live := readRecord(f, now)
	if !live || (rec.Notice == "" && rec.Escalate == "") || now.Unix() <= rec.Seen {
		return nil
	}
	rec.Seen = now.Unix()
	if err := writeRecord(f, rec); err != nil {
		return fmt.Errorf("diskclaim: %s: %w", path, err)
	}
	return nil
}

// deviceIDs reads the device id of each path through c.dev, then sorts and
// deduplicates the ids so locks are always taken in one fixed order.
func (c *Claims) deviceIDs(paths []string) ([]uint64, error) {
	seen := make(map[uint64]bool, len(paths))
	ids := make([]uint64, 0, len(paths))
	for _, path := range paths {
		id, err := c.dev(path)
		if err != nil {
			return nil, fmt.Errorf("diskclaim: %s: %w", path, err)
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, nil
}

// path returns the record file of one volume.
func (c *Claims) path(id uint64) string {
	return filepath.Join(c.dir, strconv.FormatUint(id, 10)+".json")
}

// readRecord reads one volume's record from f and reports whether it is live
// at now. A missing, empty, damaged, future or expired record gives a zero
// record and false, so both kinds are dropped.
func readRecord(f *os.File, now time.Time) (record, bool) {
	data, err := io.ReadAll(f)
	if err != nil {
		return record{}, false
	}
	var rec record
	if err := json.Unmarshal(data, &rec); err != nil {
		return record{}, false
	}
	if !withinWindow(rec.Seen, now) {
		return record{}, false
	}
	return rec, true
}

// withinWindow reports whether seen is at most liveWindow from now in either
// direction. The bounds are compared in unix seconds, so a damaged seen far in
// the past or future cannot overflow the distance.
func withinWindow(seen int64, now time.Time) bool {
	lo := now.Add(-liveWindow).Unix()
	hi := now.Add(liveWindow).Unix()
	return seen >= lo && seen <= hi
}

// writeRecord replaces the content of f in place. It never renames another
// file over f, because the lock lives on this inode.
func writeRecord(f *os.File, rec record) error {
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if err := f.Truncate(0); err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	_, err = f.Write(data)
	return err
}
