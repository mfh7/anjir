package liveness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

// testNow is the checked_at every entry these tests write carries.
var testNow = time.Unix(1763784000, 0).UTC()

// writeFile puts content at path, failing the test on any error.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", filepath.Base(path), err)
	}
}

func TestLivenessPath(t *testing.T) {
	want := filepath.Join("/h", ".anjir2", "lane-liveness.json")
	if got := Path("/h"); got != want {
		t.Errorf("Path = %q, want %q", got, want)
	}
}

// TestLivenessLoadShapes covers every file and every entry shape v1 reads as no
// answer, so a caller never has to check an error that cannot come.
func TestLivenessLoadShapes(t *testing.T) {
	const valid = `{"usable":false,"reason":"subscription_status=canceled","checked_at":1763784000}`
	validEntry := Entry{Reason: "subscription_status=canceled", CheckedAt: testNow}
	empty := map[string]Entry{}

	cases := []struct {
		name    string
		content string
		write   bool
		want    map[string]Entry
	}{
		{"no file", "", false, empty},
		{"not json", "not json", true, empty},
		{"array", `[]`, true, empty},
		{"null", `null`, true, empty},
		{"string", `"x"`, true, empty},
		{"number", `5`, true, empty},
		{"over 1 MiB", string(bytes.Repeat([]byte("a"), maxFile+1)), true, empty},
		{"one entry", `{"a":` + valid + `}`, true, map[string]Entry{"a": validEntry}},
		{"float checked_at", `{"a":{"usable":false,"reason":"subscription_status=canceled","checked_at":1763784000.7}}`,
			true, map[string]Entry{"a": validEntry}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "lane-liveness.json")
			if tc.write {
				writeFile(t, path, tc.content)
			}
			got := Load(path)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Load = %#v, want %#v", got, tc.want)
			}
		})
	}

	// An invalid entry is left out while a valid one beside it is read.
	for _, tc := range []struct{ name, entry string }{
		{"usable string", `{"usable":"true","reason":"","checked_at":1}`},
		{"usable null", `{"usable":null,"reason":"","checked_at":1}`},
		{"usable absent", `{"reason":"","checked_at":1}`},
		{"reason number", `{"usable":true,"reason":5,"checked_at":1}`},
		{"reason absent", `{"usable":true,"checked_at":1}`},
		{"checked_at bool", `{"usable":true,"reason":"","checked_at":true}`},
		{"checked_at string", `{"usable":true,"reason":"","checked_at":"1"}`},
		{"checked_at absent", `{"usable":true,"reason":""}`},
		{"checked_at negative", `{"usable":true,"reason":"","checked_at":-1}`},
		{"checked_at too large", `{"usable":true,"reason":"","checked_at":1e300}`},
		{"entry array", `[]`},
		{"entry null", `null`},
		{"entry string", `"x"`},
	} {
		t.Run("skip "+tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "lane-liveness.json")
			writeFile(t, path, `{"good":`+valid+`,"bad":`+tc.entry+`}`)
			want := map[string]Entry{"good": validEntry}
			if got := Load(path); !reflect.DeepEqual(got, want) {
				t.Errorf("Load = %#v, want only the valid entry", got)
			}
		})
	}
}

// TestLivenessPutKeepsOthers pins that Put writes one key and leaves every
// other value as it was, including a value this package would never accept and
// one with spaces and an HTML-escapable character.
func TestLivenessPutKeepsOthers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lane-liveness.json")
	const original = `{"x":{"usable":"odd"},"y":{"usable":true,"reason":"","checked_at":1},` +
		`"foreign":{ "usable" : "<odd>" }}`
	writeFile(t, path, original)
	var before map[string]any
	if err := json.Unmarshal([]byte(original), &before); err != nil {
		t.Fatalf("decode the original: %v", err)
	}

	if err := Put(path, "z", Entry{Usable: true, CheckedAt: testNow}); err != nil {
		t.Fatalf("Put z: %v", err)
	}
	after := readRaw(t, path)
	if len(after) != 4 {
		t.Errorf("keys after Put = %d, want 4", len(after))
	}
	for _, key := range []string{"x", "y", "foreign"} {
		if got := decodeAny(t, after[key]); !reflect.DeepEqual(got, before[key]) {
			t.Errorf("%s = %#v, want %#v unchanged", key, got, before[key])
		}
	}
	wantZ := fmt.Sprintf(`{"usable":true,"reason":"","checked_at":%d}`, testNow.Unix())
	if got := string(after["z"]); got != wantZ {
		t.Errorf("z = %s, want %s", got, wantZ)
	}

	// A second Put replaces only its own key.
	later := Entry{Usable: false, Reason: "subscription_status=canceled", CheckedAt: testNow.Add(time.Hour)}
	if err := Put(path, "y", later); err != nil {
		t.Fatalf("Put y: %v", err)
	}
	after = readRaw(t, path)
	if len(after) != 4 {
		t.Errorf("keys after the second Put = %d, want 4", len(after))
	}
	if got, want := string(after["y"]),
		fmt.Sprintf(`{"usable":false,"reason":"subscription_status=canceled","checked_at":%d}`, later.CheckedAt.Unix()); got != want {
		t.Errorf("y = %s, want %s", got, want)
	}
	for _, key := range []string{"x", "foreign"} {
		if got := decodeAny(t, after[key]); !reflect.DeepEqual(got, before[key]) {
			t.Errorf("%s = %#v after the second Put, want %#v", key, got, before[key])
		}
	}
	if got := string(after["z"]); got != wantZ {
		t.Errorf("z = %s after the second Put, want %s", got, wantZ)
	}

	if tmp, err := filepath.Glob(filepath.Join(dir, ".lane-liveness.*")); err != nil || len(tmp) != 0 {
		t.Errorf("temp files left = %v, %v", tmp, err)
	}
	if _, err := os.Stat(path + ".lock"); err != nil {
		t.Errorf("lock file: %v", err)
	}
	checkMode(t, path, 0o600)

	t.Run("new dir", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "a", ".anjir2")
		path := filepath.Join(dir, "lane-liveness.json")
		if err := Put(path, "z", Entry{Usable: true, CheckedAt: testNow}); err != nil {
			t.Fatalf("Put into a missing dir: %v", err)
		}
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatalf("stat the new dir: %v", err)
		}
		if !info.IsDir() {
			t.Fatalf("%s is not a directory", dir)
		}
		checkMode(t, dir, 0o700)
		after := readRaw(t, path)
		if len(after) != 1 {
			t.Errorf("keys = %d, want 1", len(after))
		}
		if got := string(after["z"]); got != wantZ {
			t.Errorf("z = %s, want %s", got, wantZ)
		}
	})
}

// TestLivenessPutReplacesCorrupt pins that a file this package cannot read is
// replaced by an object that holds the new key, as v1's empty {} does.
func TestLivenessPutReplacesCorrupt(t *testing.T) {
	for _, tc := range []struct{ name, content string }{
		{"not json", "not json"},
		{"array", `[]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "lane-liveness.json")
			writeFile(t, path, tc.content)
			if err := Put(path, "z", Entry{Usable: true, CheckedAt: testNow}); err != nil {
				t.Fatalf("Put: %v", err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read the file: %v", err)
			}
			want := fmt.Sprintf(`{"z":{"usable":true,"reason":"","checked_at":%d}}`, testNow.Unix())
			if string(data) != want {
				t.Errorf("file = %s, want %s", data, want)
			}
			if got := Load(path); len(got) != 1 {
				t.Errorf("Load = %#v, want the one key", got)
			}
		})
	}
}

// TestLivenessPutUnwritable pins that a write which cannot happen is an error
// and leaves no temp file behind.
func TestLivenessPutUnwritable(t *testing.T) {
	dir := t.TempDir()
	regular := filepath.Join(dir, "regular")
	writeFile(t, regular, "x")
	path := filepath.Join(regular, "lane-liveness.json")

	if err := Put(path, "z", Entry{Usable: true, CheckedAt: testNow}); err == nil {
		t.Fatal("Put under a regular file: want an error")
	}
	if tmp, err := filepath.Glob(filepath.Join(dir, ".lane-liveness.*")); err != nil || len(tmp) != 0 {
		t.Errorf("temp files left = %v, %v", tmp, err)
	}
	if got := Load(path); len(got) != 0 {
		t.Errorf("Load = %#v, want empty", got)
	}
}

// readRaw reads path and decodes it into the raw value of each key.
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

// decodeAny decodes one raw value into its general form, which is how the test
// compares a foreign value before and after a Put (a RawMessage compares its
// compacted bytes, not the value).
func decodeAny(t *testing.T, raw json.RawMessage) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return v
}

// checkMode checks the permission bits of path. Windows reports no unix
// permission bits to compare, so it is skipped there.
func checkMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", filepath.Base(path), err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("mode of %s = %v, want %v", filepath.Base(path), got, want)
	}
}
