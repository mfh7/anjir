package ctxmeter

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// filler is a user record of about n bytes: it never qualifies as usage.
func filler(n int) string {
	return `{"type":"user","message":{"role":"user","content":"` + strings.Repeat("x", n) + `"}}`
}

// withModel returns an assistant record that qualifies with the given model.
func withModel(model string) string {
	return assistant("", `"`+model+`"`, usageObj("1", "2", "3"))
}

func TestLastModelFixture(t *testing.T) {
	got, err := LastModel(okFile)
	if err != nil {
		t.Fatalf("LastModel(%s): %v", okFile, err)
	}
	if got != okModel {
		t.Fatalf("LastModel = %q, want %q", got, okModel)
	}
	u, err := LastUsage(okFile)
	if err != nil {
		t.Fatalf("LastUsage: %v", err)
	}
	if got != u.Model {
		t.Fatalf("LastModel = %q, LastUsage model = %q: they must agree", got, u.Model)
	}
}

func TestLastModelLastRecordWins(t *testing.T) {
	path := writeTranscript(t, withModel("claude-a"), withModel("claude-b"))
	if got, err := LastModel(path); err != nil || got != "claude-b" {
		t.Fatalf("LastModel = %q, %v; want claude-b", got, err)
	}
}

func TestLastModelSkipsNonQualifyingRecords(t *testing.T) {
	sidechain := assistant(`"isSidechain":true,`, `"claude-c"`, usageObj("1", "1", "1"))
	path := writeTranscript(t, withModel("claude-b"), sidechain, filler(10))
	if got, err := LastModel(path); err != nil || got != "claude-b" {
		t.Fatalf("LastModel = %q, %v; want claude-b (sidechain and user records do not count)", got, err)
	}
}

func TestLastModelRecordWithoutModelIsLast(t *testing.T) {
	noModel := assistant("", "", usageObj("1", "1", "1"))
	path := writeTranscript(t, withModel("claude-a"), noModel)
	got, err := LastModel(path)
	if err != nil {
		t.Fatalf("LastModel: %v", err)
	}
	if got != "" {
		t.Fatalf("LastModel = %q, want \"\": the last qualifying record names no model", got)
	}
}

func TestLastModelRecordBeyondFirstWindow(t *testing.T) {
	// The only qualifying record sits about 300 KiB from the end, past the first
	// 64 KiB window, so the window has to grow to find it.
	path := writeTranscript(t, withModel("claude-far"), filler(300<<10))
	if got, err := LastModel(path); err != nil || got != "claude-far" {
		t.Fatalf("LastModel = %q, %v; want claude-far", got, err)
	}
}

func TestLastModelPartialLastLineIgnored(t *testing.T) {
	partial := `{"type":"assistant","message":{"model":"claude-b","usage":{"input_tokens":1`
	path := filepath.Join(t.TempDir(), "s.jsonl")
	body := withModel("claude-a") + "\n" + partial
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if got, err := LastModel(path); err != nil || got != "claude-a" {
		t.Fatalf("LastModel = %q, %v; want claude-a (the unfinished line is being written)", got, err)
	}
}

func TestLastModelEmptyFile(t *testing.T) {
	path := writeTranscript(t)
	if _, err := LastModel(path); !errors.Is(err, ErrNoUsage) {
		t.Fatalf("err = %v, want ErrNoUsage", err)
	}
}

func TestLastModelOnlyUserRecords(t *testing.T) {
	path := writeTranscript(t, filler(20), filler(30))
	if _, err := LastModel(path); !errors.Is(err, ErrNoUsage) {
		t.Fatalf("err = %v, want ErrNoUsage", err)
	}
}

func TestLastModelMissingFile(t *testing.T) {
	_, err := LastModel(filepath.Join(t.TempDir(), "absent.jsonl"))
	if !errors.Is(err, ErrNoTranscript) {
		t.Fatalf("err = %v, want ErrNoTranscript", err)
	}
}

func TestLastModelUnreadable(t *testing.T) {
	// A directory opens but cannot be read: that is an unreadable transcript.
	_, err := LastModel(t.TempDir())
	if !errors.Is(err, ErrUnreadable) {
		t.Fatalf("err = %v, want ErrUnreadable", err)
	}
}

func TestLastModelBeyondTailCap(t *testing.T) {
	// The only qualifying record is more than tailMax bytes from the end, so the
	// bounded tail read does not reach it.
	big := filler(1 << 20)
	lines := []string{withModel("claude-far")}
	for i := 0; i < 9; i++ {
		lines = append(lines, big)
	}
	path := writeTranscript(t, lines...)
	if _, err := LastModel(path); !errors.Is(err, ErrNoUsage) {
		t.Fatalf("err = %v, want ErrNoUsage (record beyond the tail cap)", err)
	}
}
