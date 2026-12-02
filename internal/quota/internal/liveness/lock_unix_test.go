//go:build unix

package liveness

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

// TestLivenessPutConcurrent pins that 16 writers on one file keep each other's
// keys: every Put opens its own lock descriptor, which flock serializes the way
// it serializes two processes.
func TestLivenessPutConcurrent(t *testing.T) {
	// This test is about lost updates, not Put's give-up bound: on a loaded
	// machine one of sixteen writers can wait past the 2 s product bound.
	oldWait := lockWait
	lockWait = time.Minute
	t.Cleanup(func() { lockWait = oldWait })
	path := filepath.Join(t.TempDir(), "lane-liveness.json")
	const writers = 16
	want := make([]Entry, writers)
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		want[i] = Entry{Usable: true, Reason: fmt.Sprintf("w%d", i), CheckedAt: testNow}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := Put(path, fmt.Sprintf("k%d", i), want[i]); err != nil {
				t.Errorf("Put k%d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()

	got := Load(path)
	if len(got) != writers {
		t.Fatalf("Load = %d entries, want %d", len(got), writers)
	}
	for i := 0; i < writers; i++ {
		key := fmt.Sprintf("k%d", i)
		if got[key] != want[i] {
			t.Errorf("%s = %+v, want %+v", key, got[key], want[i])
		}
	}
}

// TestLivenessPutLockBusy pins that a lock held by someone else makes Put give
// up at lockWait with errLockBusy, that nothing is written then, and that the
// write goes through once the lock is free.
func TestLivenessPutLockBusy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lane-liveness.json")
	const original = `{"x":{"usable":true,"reason":"","checked_at":1}}`
	writeFile(t, path, original)

	held, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatalf("open the lock file: %v", err)
	}
	defer held.Close()
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatalf("flock: %v", err)
	}

	oldWait := lockWait
	lockWait = 50 * time.Millisecond
	t.Cleanup(func() { lockWait = oldWait })

	if err := Put(path, "z", Entry{Usable: true, CheckedAt: testNow}); !errors.Is(err, errLockBusy) {
		t.Fatalf("Put under a held lock = %v, want errLockBusy", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != original {
		t.Fatalf("file = %q, %v, want the original untouched", data, err)
	}

	if err := held.Close(); err != nil {
		t.Fatalf("close the lock file: %v", err)
	}
	if err := Put(path, "z", Entry{Usable: true, CheckedAt: testNow}); err != nil {
		t.Fatalf("Put after the lock was released: %v", err)
	}
	if got := Load(path); len(got) != 2 {
		t.Errorf("Load = %#v, want the original key and z", got)
	}
}
