//go:build unix || windows

package liveness

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestLivenessLockSecondHandle pins that a second handle cannot take the lock
// while the first holds it, that it can still read the text, and that it gets
// the lock once the first is closed.
func TestLivenessLockSecondHandle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lane-liveness.json.lock")
	first, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatalf("open first handle: %v", err)
	}
	defer first.Close()
	const text = "held"
	if _, err := first.WriteString(text); err != nil {
		t.Fatalf("write: %v", err)
	}
	locked, err := tryLock(first)
	if err != nil || !locked {
		t.Fatalf("first tryLock = %v, %v; want true, nil", locked, err)
	}

	second, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatalf("open second handle: %v", err)
	}
	defer second.Close()
	locked, err = tryLock(second)
	if err != nil || locked {
		t.Fatalf("second tryLock while held = %v, %v; want false, nil", locked, err)
	}
	data, err := io.ReadAll(second)
	if err != nil || string(data) != text {
		t.Fatalf("read through second handle = %q, %v; want %q", data, err, text)
	}

	if err := first.Close(); err != nil {
		t.Fatalf("close first handle: %v", err)
	}
	deadline := time.Now().Add(time.Second)
	for {
		locked, err = tryLock(second)
		if err != nil {
			t.Fatalf("second tryLock after close: %v", err)
		}
		if locked {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("second handle did not get the lock within a second of the first closing")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
