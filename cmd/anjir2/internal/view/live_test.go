package view

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/draw"
)

// TestOnceNoLedger: one frame of an empty repository, no escape codes.
func TestOnceNoLedger(t *testing.T) {
	repo := t.TempDir()
	var out bytes.Buffer
	if err := Once(repo, &out, 200, 24); err != nil {
		t.Fatalf("Once: %v", err)
	}
	if !strings.Contains(out.String(), "no anjir2 tasks yet in "+repo) {
		t.Errorf("frame:\n%s", out.String())
	}
	if strings.Contains(out.String(), "\x1b") {
		t.Error("--once frame has escape codes")
	}
}

// TestOnceUnreadableLedger: a file that is not a ledger is shown in the frame
// and returned as an error.
func TestOnceUnreadableLedger(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "ledger.db"), []byte("not a database at all, just text padding padding padding"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := Once(repo, &out, 80, 24)
	if err == nil {
		t.Fatal("Once on a non-ledger file: no error")
	}
	if !strings.Contains(out.String(), "error: ") {
		t.Errorf("frame has no error line:\n%s", out.String())
	}
}

// TestPaintFramesTheRedraw: a redraw starts at the home position, ends by
// clearing the rest of the screen, and erases each line but the last.
func TestPaintFramesTheRedraw(t *testing.T) {
	p := paintView(loadFrame(t.TempDir(), nil, nil), draw.View{}, 80, 24, time.Date(2026, 11, 10, 14, 5, 9, 0, time.UTC), false)
	if !strings.HasPrefix(p, "\x1b[H") || !strings.HasSuffix(p, "\x1b[K\x1b[J") {
		t.Errorf("redraw not framed by home and clear: %q", p)
	}
	if n := strings.Count(p, "\x1b[K\n"); n != 5 {
		t.Errorf("line separators = %d, want 5 for the six-line empty frame (its watchdog line)", n)
	}
	if !strings.Contains(p, "watchdog: not running") {
		t.Errorf("empty repository frame lacks its watchdog line: %q", p)
	}
	if !strings.Contains(p, "no anjir2 tasks yet") {
		t.Errorf("empty repository frame lacks its message: %q", p)
	}
}
