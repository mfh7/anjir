package diskclaim

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestMain sets HOME and CLAUDE_CONFIG_DIR to temp directories before any test
// runs, so no test reads or writes the real user's home. The guard of
// internal/testenv asks for one TestMain per test directory; it sits here
// because this ticket's scope owns no home_main_test.go.
func TestMain(m *testing.M) {
	os.Exit(testenv.Main(m))
}

// stubDev returns the same device id for every path.
func stubDev(id uint64) func(string) (uint64, error) {
	return func(string) (uint64, error) { return id, nil }
}

// claim is New with a stubbed device function, so no test needs a second real
// volume.
func claim(dir, repo string, dev func(string) (uint64, error)) *Claims {
	c := New(dir, repo)
	c.dev = dev
	return c
}

// readRec opens one record file directly.
func readRec(t *testing.T, dir string, id uint64) record {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, strconv.FormatUint(id, 10)+".json"))
	if err != nil {
		t.Fatalf("read record %d: %v", id, err)
	}
	var rec record
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatalf("record %d: %v", id, err)
	}
	return rec
}

func TestOnceOneSenderPerVolume(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	dir := t.TempDir()
	dev := stubDev(1)
	a, b := claim(dir, "A", dev), claim(dir, "B", dev)

	sends := 0
	send := func() error { sends++; return nil }

	// Two paths on one volume are one record and one send.
	by, err := a.Once(KindNotice, []string{"/w/a", "/w/b"}, now, send)
	if err != nil || by != "" || sends != 1 {
		t.Fatalf("A Once = %q, %v, sends %d; want sent, 1", by, err, sends)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("record files = %d, %v; want 1", len(entries), err)
	}

	// B does not send and gets A. A calling again gets A and sends nothing.
	by, err = b.Once(KindNotice, []string{"/w/a"}, now, send)
	if err != nil || by != "A" || sends != 1 {
		t.Fatalf("B Once = %q, %v, sends %d; want A, 1", by, err, sends)
	}
	by, err = a.Once(KindNotice, []string{"/w/a"}, now, func() error {
		t.Error("A sent a second time")
		return nil
	})
	if err != nil || by != "A" {
		t.Fatalf("A again = %q, %v; want A", by, err)
	}

	// Escalate still sends after a notice, and the notice stays live.
	by, err = b.Once(KindEscalate, []string{"/w/a"}, now, send)
	if err != nil || by != "" || sends != 2 {
		t.Fatalf("B escalate = %q, %v, sends %d; want sent, 2", by, err, sends)
	}
	if rec := readRec(t, dir, 1); rec.Notice != "A" || rec.Escalate != "B" {
		t.Fatalf("record = %+v; want notice A and escalate B", rec)
	}
	by, err = b.Once(KindNotice, []string{"/w/a"}, now, send)
	if err != nil || by != "A" || sends != 2 {
		t.Fatalf("notice after escalate = %q, %v, sends %d; want A, 2", by, err, sends)
	}

	// Two volumes with one live record: one send, both hold the new name.
	two := t.TempDir()
	byPath := func(p string) (uint64, error) {
		if p == "/one" {
			return 1, nil
		}
		return 2, nil
	}
	if _, err := claim(two, "A", byPath).Once(KindNotice, []string{"/one"}, now, func() error { return nil }); err != nil {
		t.Fatalf("A2 Once: %v", err)
	}
	twoSends := 0
	by, err = claim(two, "B", byPath).Once(KindNotice, []string{"/one", "/two"}, now, func() error {
		twoSends++
		return nil
	})
	if err != nil || by != "" || twoSends != 1 {
		t.Fatalf("B2 Once = %q, %v, sends %d; want sent, 1", by, err, twoSends)
	}
	for _, id := range []uint64{1, 2} {
		if rec := readRec(t, two, id); rec.Notice != "B" {
			t.Fatalf("volume %d = %+v; want B", id, rec)
		}
	}

	// Exactly liveWindow old is live; one second older starts a new episode.
	by, err = b.Once(KindNotice, []string{"/w/a"}, now.Add(liveWindow), send)
	if err != nil || by != "A" || sends != 2 {
		t.Fatalf("at liveWindow = %q, %v, sends %d; want A, 2", by, err, sends)
	}
	by, err = b.Once(KindNotice, []string{"/w/a"}, now.Add(liveWindow+time.Second), send)
	if err != nil || by != "" || sends != 3 {
		t.Fatalf("past liveWindow = %q, %v, sends %d; want sent, 3", by, err, sends)
	}
	if rec := readRec(t, dir, 1); rec.Notice != "B" {
		t.Fatalf("replaced record = %+v; want B", rec)
	}

	// Seen on an empty directory creates no file.
	empty := t.TempDir()
	if err := claim(empty, "A", dev).Seen([]string{"/w/a"}, now); err != nil {
		t.Fatalf("Seen on empty dir: %v", err)
	}
	if entries, err := os.ReadDir(empty); err != nil || len(entries) != 0 {
		t.Fatalf("Seen created files: %d, %v", len(entries), err)
	}

	// Seen keeps a record live beyond the window.
	keep := t.TempDir()
	ka := claim(keep, "A", dev)
	if _, err := ka.Once(KindNotice, []string{"/w/a"}, now, func() error { return nil }); err != nil {
		t.Fatalf("keep Once: %v", err)
	}
	if err := ka.Seen([]string{"/w/a"}, now.Add(5*time.Minute)); err != nil {
		t.Fatalf("Seen: %v", err)
	}
	by, err = claim(keep, "B", dev).Once(KindNotice, []string{"/w/a"}, now.Add(15*time.Minute), func() error {
		t.Error("Seen did not keep the record live")
		return nil
	})
	if err != nil || by != "A" {
		t.Fatalf("after Seen = %q, %v; want A", by, err)
	}
}

func TestOnceFailedSendLeavesNoRecord(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	dir := t.TempDir()
	dev := stubDev(7)
	a, b := claim(dir, "A", dev), claim(dir, "B", dev)

	sendErr := errors.New("agent pane refused")
	by, err := a.Once(KindNotice, []string{"/w"}, now, func() error { return sendErr })
	if by != "" || !errors.Is(err, sendErr) {
		t.Fatalf("failed Once = %q, %v; want the send error", by, err)
	}
	if errors.Is(err, ErrBusy) || errors.Is(err, ErrNotRecorded) {
		t.Fatalf("failed Once error = %v; want neither busy nor not-recorded", err)
	}
	sends := 0
	by, err = b.Once(KindNotice, []string{"/w"}, now, func() error { sends++; return nil })
	if err != nil || by != "" || sends != 1 {
		t.Fatalf("next Once = %q, %v, sends %d; want sent, 1", by, err, sends)
	}
	if rec := readRec(t, dir, 7); rec.Notice != "B" {
		t.Fatalf("record = %+v; want B", rec)
	}

	// A truncated file counts as no record and is written anew.
	bad := t.TempDir()
	if err := os.WriteFile(filepath.Join(bad, "9.json"), []byte(`{"seen":`), 0o600); err != nil {
		t.Fatalf("write damaged record: %v", err)
	}
	sends = 0
	by, err = claim(bad, "C", stubDev(9)).Once(KindNotice, []string{"/w"}, now, func() error {
		sends++
		return nil
	})
	if err != nil || by != "" || sends != 1 {
		t.Fatalf("damaged Once = %q, %v, sends %d; want sent, 1", by, err, sends)
	}
	if rec := readRec(t, bad, 9); rec.Notice != "C" {
		t.Fatalf("rewritten record = %+v; want C", rec)
	}

	// A seen value far past or far ahead cannot overflow the window: it counts
	// as no record and the file is written anew.
	for _, seen := range []int64{math.MinInt64, math.MaxInt64} {
		extreme := t.TempDir()
		data := []byte(`{"seen":` + strconv.FormatInt(seen, 10) + `,"notice":"A"}`)
		if err := os.WriteFile(filepath.Join(extreme, "11.json"), data, 0o600); err != nil {
			t.Fatalf("write extreme record: %v", err)
		}
		sends = 0
		by, err = claim(extreme, "E", stubDev(11)).Once(KindNotice, []string{"/w"}, now, func() error {
			sends++
			return nil
		})
		if err != nil || by != "" || sends != 1 {
			t.Fatalf("extreme seen %d Once = %q, %v, sends %d; want sent, 1", seen, by, err, sends)
		}
	}

	// A record directory whose parent is a regular file cannot be made: no
	// send, and an error that is neither ErrBusy nor ErrNotRecorded.
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	sent := false
	by, err = claim(filepath.Join(blocker, "records"), "D", dev).Once(KindNotice, []string{"/w"}, now, func() error {
		sent = true
		return nil
	})
	if err == nil || by != "" || sent {
		t.Fatalf("broken dir Once = %q, %v, sent %v; want error and no send", by, err, sent)
	}
	if errors.Is(err, ErrBusy) || errors.Is(err, ErrNotRecorded) {
		t.Fatalf("broken dir error = %v; want neither busy nor not-recorded", err)
	}
}

func TestOnceBusyLock(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	dir := t.TempDir()
	path := filepath.Join(dir, "42.json")
	held, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatalf("open record: %v", err)
	}
	defer held.Close()
	locked, err := tryLock(held)
	if err != nil || !locked {
		t.Fatalf("hold lock = %v, %v; want held", locked, err)
	}
	const seeded = `{"seen":1700000000,"notice":"A"}`
	if _, err := held.WriteString(seeded); err != nil {
		t.Fatalf("seed record: %v", err)
	}

	sent := false
	by, err := claim(dir, "B", stubDev(42)).Once(KindEscalate, []string{"/w"}, now, func() error {
		sent = true
		return nil
	})
	if by != "" || sent {
		t.Fatalf("busy Once = %q, sent %v; want no send", by, sent)
	}
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("busy Once error = %v; want ErrBusy", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read record: %v", err)
	}
	if string(data) != seeded {
		t.Fatalf("record changed while locked: %q", data)
	}
}
