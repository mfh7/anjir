package usagecache

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 11, 22, 4, 0, 0, 0, time.UTC)

func readRaw(t *testing.T, path string) map[string]json.RawMessage {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", filepath.Base(path), err)
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode %s: %v", filepath.Base(path), err)
	}
	return out
}

// TestUsageCacheFile pins the file's mode, the fields it holds and that a
// stored 429 keeps the windows and another key.
func TestUsageCacheFile(t *testing.T) {
	home := t.TempDir()
	path := Path(home)
	if want := filepath.Join(home, ".anjir2", "claude-usage.json"); path != want {
		t.Fatalf("Path = %q, want %q", path, want)
	}
	reset, otherReset := testNow.Add(24*time.Hour), testNow.Add(48*time.Hour)
	keyA, keyB := "claude:/tmp/a", "claude:/tmp/b"
	windowsA := []Window{{Name: "5h", UsedPct: 9}, {Name: "1wk", UsedPct: 35.5, Resets: reset}}
	if err := StoreAnswer(path, keyA, testNow.Add(700*time.Millisecond), windowsA); err != nil {
		t.Fatalf("StoreAnswer a: %v", err)
	}
	if err := StoreAnswer(path, keyB, testNow, []Window{{Name: "5h", UsedPct: 50, Resets: otherReset}}); err != nil {
		t.Fatalf("StoreAnswer b: %v", err)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("mode of %s = %v, %v; want 0600", filepath.Base(path), info, err)
		}
	}
	before := readRaw(t, path)
	if len(before) != 2 {
		t.Fatalf("file keys = %d, want 2", len(before))
	}
	var entryA map[string]json.RawMessage
	if err := json.Unmarshal(before[keyA], &entryA); err != nil {
		t.Fatalf("decode entry a: %v", err)
	}
	for name := range entryA {
		if name != "read_at" && name != "limited_at" && name != "windows" {
			t.Errorf("entry field %q is not read_at, limited_at or windows", name)
		}
	}
	if got := string(entryA["read_at"]); got != fmt.Sprint(testNow.Unix()) {
		t.Errorf("read_at = %s, want whole seconds %d", got, testNow.Unix())
	}
	if _, ok := entryA["limited_at"]; ok {
		t.Error("fresh answer has a limited_at field, want none")
	}
	var diskWindows []map[string]json.RawMessage
	if err := json.Unmarshal(entryA["windows"], &diskWindows); err != nil || len(diskWindows) != 2 {
		t.Fatalf("windows = %s (%v), want two", entryA["windows"], err)
	}
	for _, w := range diskWindows {
		for name := range w {
			if name != "name" && name != "used_pct" && name != "resets_at" {
				t.Errorf("window field %q is not name, used_pct or resets_at", name)
			}
		}
	}
	if _, ok := diskWindows[0]["resets_at"]; ok {
		t.Error("window without a reset time has resets_at, want none")
	}
	if got := string(diskWindows[1]["resets_at"]); got != fmt.Sprint(reset.Unix()) {
		t.Errorf("resets_at = %s, want %d", got, reset.Unix())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{`"token"`, `"body"`, `"email"`, `"account"`, `"org"`, `"organization"`} {
		if strings.Contains(string(data), forbidden) {
			t.Errorf("file holds forbidden field %s", forbidden)
		}
	}
	got := Load(path)
	wantA := Entry{ReadAt: testNow, Windows: windowsA}
	if !reflect.DeepEqual(got[keyA], wantA) {
		t.Errorf("entry a = %+v, want %+v", got[keyA], wantA)
	}
	if !got[keyB].ReadAt.Equal(testNow) || len(got[keyB].Windows) != 1 || !got[keyB].Windows[0].Resets.Equal(otherReset) {
		t.Errorf("entry b = %+v, want the other key's answer", got[keyB])
	}
	limitAt := testNow.Add(30 * time.Second)
	if err := StoreLimit(path, keyA, limitAt); err != nil {
		t.Fatalf("StoreLimit: %v", err)
	}
	after := readRaw(t, path)
	if string(after[keyB]) != string(before[keyB]) {
		t.Errorf("other key changed by StoreLimit: %s, want %s", after[keyB], before[keyB])
	}
	wantLimited := wantA
	wantLimited.LimitedAt = limitAt
	if got = Load(path); !reflect.DeepEqual(got[keyA], wantLimited) {
		t.Errorf("entry a after 429 = %+v, want %+v", got[keyA], wantLimited)
	}
	newRead, newWindows := testNow.Add(time.Minute), []Window{{Name: "5h", UsedPct: 12}}
	if err := StoreAnswer(path, keyA, newRead, newWindows); err != nil {
		t.Fatalf("StoreAnswer after 429: %v", err)
	}
	if got = Load(path); !got[keyA].LimitedAt.IsZero() || !got[keyA].ReadAt.Equal(newRead) || !reflect.DeepEqual(got[keyA].Windows, newWindows) {
		t.Errorf("entry a after new answer = %+v, want the new answer and no 429", got[keyA])
	}
	for _, raw := range []string{
		`{"claude:/tmp/x":{"read_at":1,"windows":[{"name":"5h","used_pct":null}]}}`,
		`{"claude:/tmp/x":{"read_at":1,"windows":[{"name":"5h"}]}}`,
	} {
		if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := Load(path); len(got) != 0 {
			t.Errorf("Load(%s) = %+v, want a broken window left out", raw, got)
		}
	}
}
