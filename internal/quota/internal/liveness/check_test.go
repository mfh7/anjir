package liveness

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// askCounter is an Ask that counts its calls and always gives the same answer.
type askCounter struct {
	usable bool
	reason string
	ok     bool
	calls  int
}

func (a *askCounter) ask() (bool, string, bool) {
	a.calls++
	return a.usable, a.reason, a.ok
}

// checkPath is a liveness file path in a fresh temp dir.
func checkPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "lane-liveness.json")
}

// sameEntry reports whether two entries hold the same verdict and instant.
func sameEntry(got, want Entry) bool {
	return got.Usable == want.Usable && got.Reason == want.Reason && got.CheckedAt.Equal(want.CheckedAt)
}

func TestLivenessCheckCached(t *testing.T) {
	path := checkPath(t)
	cached := Entry{Usable: false, Reason: "subscription_status=canceled", CheckedAt: testNow.Add(-5 * time.Hour)}
	if err := Put(path, "claude:a", cached); err != nil {
		t.Fatalf("Put: %v", err)
	}
	ask := &askCounter{usable: true, ok: true}
	if got := Check(path, "claude:a", testNow, ask.ask); !sameEntry(got, cached) {
		t.Errorf("Check = %+v, want the cached %+v", got, cached)
	}
	if ask.calls != 0 {
		t.Errorf("ask called %d times, want none inside the TTL", ask.calls)
	}

	// Exactly TTL old is stale: v1 tests now - checked_at < LIVENESS_TTL.
	path = checkPath(t)
	stale := Entry{Usable: false, Reason: "subscription_status=canceled", CheckedAt: testNow.Add(-TTL)}
	if err := Put(path, "claude:a", stale); err != nil {
		t.Fatalf("Put: %v", err)
	}
	ask = &askCounter{usable: true, ok: true}
	fresh := Entry{Usable: true, CheckedAt: testNow}
	if got := Check(path, "claude:a", testNow, ask.ask); !sameEntry(got, fresh) {
		t.Errorf("Check = %+v, want the asked %+v", got, fresh)
	}
	if ask.calls != 1 {
		t.Errorf("ask called %d times at exactly the TTL, want once", ask.calls)
	}
	if got := Load(path)["claude:a"]; !sameEntry(got, fresh) {
		t.Errorf("Load = %+v, want the new entry %+v", got, fresh)
	}
}

func TestLivenessCheckAsks(t *testing.T) {
	path := checkPath(t)
	// The clock carries a sub-second part, which the entry drops.
	now := testNow.Add(500 * time.Millisecond)
	want := Entry{Usable: false, Reason: "subscription_status=canceled", CheckedAt: testNow}
	ask := &askCounter{usable: want.Usable, reason: want.Reason, ok: true}

	if got := Check(path, "claude:a", now, ask.ask); !sameEntry(got, want) {
		t.Errorf("Check = %+v, want %+v", got, want)
	}
	if ask.calls != 1 {
		t.Errorf("ask called %d times with no cache, want once", ask.calls)
	}
	if got := Load(path)["claude:a"]; !sameEntry(got, want) {
		t.Errorf("Load = %+v, want the written entry %+v", got, want)
	}

	// An hour later the entry stands and nothing asks again.
	if got := Check(path, "claude:a", now.Add(time.Hour), ask.ask); !sameEntry(got, want) {
		t.Errorf("Check an hour later = %+v, want %+v", got, want)
	}
	if ask.calls != 1 {
		t.Errorf("ask called %d times inside the TTL, want once", ask.calls)
	}
}

func TestLivenessCheckFailOpen(t *testing.T) {
	path := checkPath(t)
	ask := &askCounter{ok: false}

	// No answer and no cache: usable with no instant, and nothing written.
	got := Check(path, "claude:a", testNow, ask.ask)
	if ask.calls != 1 {
		t.Errorf("ask called %d times, want once", ask.calls)
	}
	if !got.Usable || got.Reason != "" || !got.CheckedAt.IsZero() {
		t.Errorf("Check = %+v, want usable with no reason and no instant", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("stat of the file = %v, want not-exist: no answer writes nothing", err)
	}

	// A cached answer of any age stands when the ask gives no answer.
	old := Entry{Usable: false, Reason: "subscription_status=canceled", CheckedAt: testNow.Add(-30 * time.Hour)}
	if err := Put(path, "claude:a", old); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if got := Check(path, "claude:a", testNow, ask.ask); !sameEntry(got, old) {
		t.Errorf("Check = %+v, want the cached %+v", got, old)
	}
	if ask.calls != 2 {
		t.Errorf("ask called %d times, want twice", ask.calls)
	}
	if got := Load(path)["claude:a"]; !sameEntry(got, old) {
		t.Errorf("Load = %+v, want the cached entry %+v", got, old)
	}
}

// TestLivenessCheckWriteFails pins that a write which cannot happen costs the
// answer nothing: Check returns the asked entry, as v1 skips a failed write.
func TestLivenessCheckWriteFails(t *testing.T) {
	dir := t.TempDir()
	regular := filepath.Join(dir, "regular")
	writeFile(t, regular, "x")
	path := filepath.Join(regular, "lane-liveness.json")

	ask := &askCounter{usable: false, reason: "subscription_status=canceled", ok: true}
	want := Entry{Usable: false, Reason: "subscription_status=canceled", CheckedAt: testNow}
	if got := Check(path, "claude:a", testNow, ask.ask); !sameEntry(got, want) {
		t.Errorf("Check = %+v, want the asked %+v", got, want)
	}
	if ask.calls != 1 {
		t.Errorf("ask called %d times, want once", ask.calls)
	}
	if got := Load(path); len(got) != 0 {
		t.Errorf("Load = %+v, want empty", got)
	}
}
