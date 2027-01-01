package usage

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// piSessionHeader is the first line of a pi session file.
func piSessionHeader(ts string) string {
	return `{"type":"session","version":3,"id":"s1","timestamp":"` + ts + `","cwd":"/work/pi"}`
}

// sinceSessionDir returns the pi session directory of a fresh home.
func sinceSessionDir(t *testing.T) (Locator, string, string) {
	t.Helper()
	home := t.TempDir()
	loc := Locator{Home: home}
	cwd := "/work/pi"
	return loc, cwd, piSessionDir(loc, cwd)
}

// piReviewerError is a pi provider error record of the reviewer's session.
const piReviewerError = `{"type":"message","id":"m9","timestamp":"2026-11-15T14:06:50.000Z","message":{"role":"assistant","stopReason":"error","responseId":"r9","errorMessage":"429: {\"code\":\"free_quota_rpm\",\"message\":\"slow down\",\"type\":\"rate_limit_exceeded\"}"}}`

func TestLastAPIErrorSinceSkipsOlderSession(t *testing.T) {
	loc, cwd, dir := sinceSessionDir(t)
	since := time.Date(2026, 11, 15, 14, 6, 0, 0, time.UTC)
	// The writer's session started first and holds an error; its file is even
	// the most recently written one, which must not matter.
	writeLines(t, filepath.Join(dir, "writer.jsonl"),
		piSessionHeader("2026-11-15T13:53:23Z"),
		piErrorFreeQuota,
	)
	now := time.Date(2026, 11, 15, 14, 30, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(dir, "writer.jsonl"), now, now); err != nil {
		t.Fatal(err)
	}
	if e, ok, err := loc.LastAPIErrorSince("pi", cwd, since); e != (APIError{}) || ok || err != nil {
		t.Fatalf("writer session only = %+v, %v, %v; want no record of this run", e, ok, err)
	}
	// The reviewer's session started with the round and holds its own error.
	writeLines(t, filepath.Join(dir, "reviewer.jsonl"),
		piSessionHeader("2026-11-15T14:06:47Z"),
		piReviewerError,
	)
	e, ok, err := loc.LastAPIErrorSince("pi", cwd, since)
	if err != nil || !ok {
		t.Fatalf("reviewer session = %+v, %v, %v", e, ok, err)
	}
	if e.ID != "r9" || e.Code != "free_quota_rpm" {
		t.Fatalf("record = %+v, want the reviewer's", e)
	}
}

func TestLastAPIErrorSinceSkew(t *testing.T) {
	loc, cwd, dir := sinceSessionDir(t)
	since := time.Date(2026, 11, 15, 14, 6, 0, 0, time.UTC)
	// A header 1 s before the round's start counts: clocks differ.
	writeLines(t, filepath.Join(dir, "near.jsonl"),
		piSessionHeader("2026-11-15T14:05:59Z"),
		piErrorFreeQuota,
	)
	if e, ok, err := loc.LastAPIErrorSince("pi", cwd, since); err != nil || !ok || e.ID != "r1" {
		t.Fatalf("header 1 s before since = %+v, %v, %v; want the record", e, ok, err)
	}
	// A header 5 s before it is another session, skipped.
	writeLines(t, filepath.Join(dir, "near.jsonl"),
		piSessionHeader("2026-11-15T14:05:55Z"),
		piErrorFreeQuota,
	)
	if e, ok, err := loc.LastAPIErrorSince("pi", cwd, since); e != (APIError{}) || ok || err != nil {
		t.Fatalf("header 5 s before since = %+v, %v, %v; want none", e, ok, err)
	}
}

func TestLastAPIErrorSinceClaude(t *testing.T) {
	home, claudeDir := t.TempDir(), t.TempDir()
	loc := Locator{Home: home, ClaudeDir: claudeDir}
	cwd := "/work/claude"
	dir := claudeSessionDir(loc, cwd)
	since := time.Date(2026, 11, 15, 14, 6, 0, 0, time.UTC)
	// The start time is the timestamp of the file's first record.
	writeLines(t, filepath.Join(dir, "writer.jsonl"),
		lineOK,
		line429,
	)
	if e, ok, err := loc.LastAPIErrorSince("claude", cwd, since); e != (APIError{}) || ok || err != nil {
		t.Fatalf("writer session = %+v, %v, %v; want none", e, ok, err)
	}
	reviewer := `{"type":"user","uuid":"u-first","timestamp":"2026-11-15T14:06:47Z","message":{"content":"review this"}}`
	writeLines(t, filepath.Join(dir, "reviewer.jsonl"),
		reviewer,
		line429,
	)
	e, ok, err := loc.LastAPIErrorSince("claude", cwd, since)
	if err != nil || !ok || e.ID != "u-429" {
		t.Fatalf("reviewer session = %+v, %v, %v; want the 429 record", e, ok, err)
	}
}

// A session file whose start time cannot be read never counts: a missing
// header, a broken first line and an oversized first line are all skipped.
func TestLastAPIErrorSinceUnknownStartSkipped(t *testing.T) {
	loc, cwd, dir := sinceSessionDir(t)
	since := time.Date(2026, 11, 15, 14, 6, 0, 0, time.UTC)
	writeLines(t, filepath.Join(dir, "noheader.jsonl"), piErrorFreeQuota)
	writeLines(t, filepath.Join(dir, "broken.jsonl"), `{"type":"session",`, piErrorFreeQuota)
	long := `{"type":"session","timestamp":"2026-11-15T14:06:47Z","pad":"` + strings.Repeat("x", apiStartBytes) + `"}`
	writeLines(t, filepath.Join(dir, "long.jsonl"), long, piErrorFreeQuota)
	if e, ok, err := loc.LastAPIErrorSince("pi", cwd, since); e != (APIError{}) || ok || err != nil {
		t.Fatalf("unknown starts = %+v, %v, %v; want none", e, ok, err)
	}
}

// The T-721 case: Claude Code opens every transcript with a mode line that has
// no timestamp, and the reviewer's error sat behind it.
func TestLastAPIErrorSinceClaudeModeFirstLine(t *testing.T) {
	home, claudeDir := t.TempDir(), t.TempDir()
	loc := Locator{Home: home, ClaudeDir: claudeDir}
	cwd := "/work/claude"
	dir := claudeSessionDir(loc, cwd)
	since := time.Date(2026, 11, 15, 14, 6, 0, 0, time.UTC)
	const modeLine = `{"type":"mode","mode":"normal","sessionId":"0610969d-2572-4999-9a2c-c7903c8b83dd"}`
	const permLine = `{"type":"permission-mode","permissionMode":"default"}`
	writeLines(t, filepath.Join(dir, "writer.jsonl"),
		modeLine,
		permLine,
		`{"type":"user","uuid":"u-writer","timestamp":"2026-11-15T13:53:23Z","message":{"content":"write it"}}`,
		line429,
	)
	if e, ok, err := loc.LastAPIErrorSince("claude", cwd, since); e != (APIError{}) || ok || err != nil {
		t.Fatalf("writer session = %+v, %v, %v; want none", e, ok, err)
	}
	writeLines(t, filepath.Join(dir, "reviewer.jsonl"),
		modeLine,
		permLine,
		`{"type":"user","uuid":"u-reviewer","timestamp":"2026-11-15T14:06:47Z","message":{"content":"review it"}}`,
		`{"type":"assistant","isApiErrorMessage":true,"apiErrorStatus":403,"error":"oauth_org_not_allowed","timestamp":"2026-11-15T14:06:48.000Z","uuid":"u-403","message":{"content":[{"type":"text","text":"Claude Code can't use your Claude subscription, usually because a payment is past due"}]}}`,
	)
	e, ok, err := loc.LastAPIErrorSince("claude", cwd, since)
	if err != nil || !ok {
		t.Fatalf("reviewer session = %+v, %v, %v; want the 403 record", e, ok, err)
	}
	if e.ID != "u-403" || e.Status != 403 || e.ErrorKind != "oauth_org_not_allowed" {
		t.Fatalf("record = %+v, want the reviewer's 403", e)
	}
}

// TestSessionStartClaudeHead pins the start rule of a claude file against every
// head shape that gives a start and every one that leaves it unknown.
func TestSessionStartClaudeHead(t *testing.T) {
	const modeLine = `{"type":"mode","mode":"normal","sessionId":"0610969d"}`
	const ts = "2026-11-15T14:06:47Z"
	start := time.Date(2026, 11, 15, 14, 6, 47, 0, time.UTC)
	user := func(timestamp string) string {
		return `{"type":"user","uuid":"u1","timestamp":"` + timestamp + `","message":{"content":"hi"}}`
	}
	long := `{"type":"user","timestamp":"` + ts + `","pad":"` + strings.Repeat("x", apiStartBytes) + `"}`
	cases := []struct {
		name    string
		harness string
		lines   []string
		want    time.Time
		wantOK  bool
	}{
		{"mode then timestamp", "claude", []string{modeLine, user(ts)}, start, true},
		{"first record timestamped", "claude", []string{user(ts)}, start, true},
		{"only untimestamped lines", "claude", []string{modeLine, `{"type":"permission-mode","permissionMode":"default"}`}, time.Time{}, false},
		{"broken line before the timestamp", "claude", []string{`{"type":"mode",`, user(ts)}, time.Time{}, false},
		{"unparsable first timestamp", "claude", []string{modeLine, user("not-a-time"), user(ts)}, time.Time{}, false},
		{"last line cut by the bound", "claude", []string{modeLine, long}, time.Time{}, false},
		{"first line longer than the bound", "claude", []string{long}, time.Time{}, false},
		{"empty file", "claude", nil, time.Time{}, false},
		{"pi: mode-like line 1", "pi", []string{modeLine, piSessionHeader(ts)}, time.Time{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "s.jsonl")
			if len(c.lines) == 0 {
				if err := os.WriteFile(path, nil, 0o644); err != nil {
					t.Fatal(err)
				}
			} else {
				writeLines(t, path, c.lines...)
			}
			got, ok, err := sessionStart(path, c.harness)
			if err != nil {
				t.Fatalf("sessionStart = %v, %v, %v", got, ok, err)
			}
			if ok != c.wantOK || !got.Equal(c.want) {
				t.Fatalf("sessionStart = %v, %v; want %v, %v", got, ok, c.want, c.wantOK)
			}
		})
	}
}

// TestLastAPIErrorSinceErrors pins the read errors of the claude session
// listing and of the session head: a directory or a file that exists but
// cannot be read is an error, not an empty answer.
func TestLastAPIErrorSinceErrors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows ignores permission bits, so the files stay readable")
	}
	if os.Geteuid() == 0 {
		t.Skip("permission bits do not stop root")
	}
	since := time.Date(2026, 11, 15, 14, 6, 0, 0, time.UTC)
	t.Run("unreadable session directory", func(t *testing.T) {
		loc := Locator{Home: t.TempDir(), ClaudeDir: t.TempDir()}
		cwd := "/work/locked"
		dir := claudeSessionDir(loc, cwd)
		writeLines(t, filepath.Join(dir, "s.jsonl"), line429)
		if err := os.Chmod(dir, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		_, _, err := loc.LastAPIErrorSince("claude", cwd, since)
		if err == nil || !strings.Contains(err.Error(), "no readable claude session directory") {
			t.Fatalf("error = %v, want no readable claude session directory", err)
		}
	})
	t.Run("unreadable session file", func(t *testing.T) {
		loc := Locator{Home: t.TempDir(), ClaudeDir: t.TempDir()}
		cwd := "/work/locked"
		path := filepath.Join(claudeSessionDir(loc, cwd), "s.jsonl")
		writeLines(t, path, line429)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
		if _, _, err := loc.LastAPIErrorSince("claude", cwd, since); err == nil {
			t.Fatal("unreadable session file: want an error")
		}
	})
}
