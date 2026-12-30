//go:build unix

package usagecache

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestUsageCacheLockBusy pins that a held lock drops the write, leaves the file
// untouched and does not stop reading; the write goes through once it is free.
func TestUsageCacheLockBusy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude-usage.json")
	key := "claude:/tmp/a"
	if err := StoreAnswer(path, key, testNow, []Window{{Name: "5h", UsedPct: 9}}); err != nil {
		t.Fatalf("StoreAnswer: %v", err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	held, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	if err := syscall.Flock(int(held.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	_ = StoreAnswer(path, key, testNow.Add(time.Minute), []Window{{Name: "1wk", UsedPct: 80}})
	if data, err := os.ReadFile(path); err != nil || string(data) != string(original) {
		t.Fatalf("file after blocked write = %q, %v; want untouched", data, err)
	}
	if got := Load(path); !got[key].ReadAt.Equal(testNow) || len(got[key].Windows) != 1 || got[key].Windows[0].Name != "5h" {
		t.Fatalf("Load under held lock = %+v; want original", got)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	later := testNow.Add(time.Minute)
	if err := StoreAnswer(path, key, later, []Window{{Name: "1wk", UsedPct: 80}}); err != nil {
		t.Fatalf("StoreAnswer after release: %v", err)
	}
	if got := Load(path); !got[key].ReadAt.Equal(later) || len(got[key].Windows) != 1 || got[key].Windows[0].Name != "1wk" {
		t.Fatalf("Load after write = %+v; want new answer", got)
	}
}
