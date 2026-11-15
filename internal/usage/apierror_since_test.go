package usage

import (
	"os"
	"path/filepath"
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
