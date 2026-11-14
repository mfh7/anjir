package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// writeSession creates a session file in dir with the given modification time.
func writeSession(t *testing.T, dir, name string, mtime time.Time) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func TestLastActivityNewestSessionFile(t *testing.T) {
	home := t.TempDir()
	loc := Locator{Home: home, ClaudeDir: filepath.Join(home, ".claude")}
	cwd := "/work/app.v2"
	dir := claudeSessionDir(loc, cwd)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	newest := old.Add(7 * time.Minute)
	writeSession(t, dir, "a.jsonl", old)
	writeSession(t, dir, "b.jsonl", newest)
	writeSession(t, dir, "notes.txt", newest.Add(time.Hour)) // not a session file
	if err := os.Mkdir(filepath.Join(dir, "sub.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := loc.LastActivity("claude", cwd)
	if err != nil {
		t.Fatalf("LastActivity: %v", err)
	}
	if !got.Equal(newest) {
		t.Fatalf("LastActivity = %v, want newest session mtime %v", got, newest)
	}
}

func TestLastActivityPiSessions(t *testing.T) {
	home := t.TempDir()
	loc := Locator{Home: home, ClaudeDir: filepath.Join(home, ".claude")}
	cwd := "/work/pi-repo"
	dir := piSessionDir(loc, cwd)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mtime := time.Date(2026, 11, 9, 11, 0, 0, 0, time.UTC)
	writeSession(t, dir, "s.jsonl", mtime)
	got, err := loc.LastActivity("pi", cwd)
	if err != nil || !got.Equal(mtime) {
		t.Fatalf("LastActivity(pi) = %v, %v; want %v", got, err, mtime)
	}
}

func TestLastActivityEmptyDirIsZeroTime(t *testing.T) {
	home := t.TempDir()
	loc := Locator{Home: home, ClaudeDir: filepath.Join(home, ".claude")}
	cwd := "/work/empty"
	if err := os.MkdirAll(claudeSessionDir(loc, cwd), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := loc.LastActivity("claude", cwd)
	if err != nil {
		t.Fatalf("LastActivity on an empty directory: %v", err)
	}
	if !got.IsZero() {
		t.Fatalf("LastActivity = %v, want the zero time", got)
	}
}

func TestLastActivityErrors(t *testing.T) {
	home := t.TempDir()
	loc := Locator{Home: home, ClaudeDir: filepath.Join(home, ".claude")}
	if _, err := loc.LastActivity("claude", "/work/missing"); err == nil {
		t.Fatal("missing session directory: want an error")
	}
	if _, err := loc.LastActivity("opencode", "/work/x"); err == nil {
		t.Fatal("unsupported harness: want an error")
	}
	if _, err := loc.LastActivity("claude", ""); err == nil {
		t.Fatal("empty cwd: want an error")
	}
}
