package usage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

const (
	winFrom = "2026-11-09T05:00:00Z"
	winTo   = "2026-11-09T05:30:00Z"
	cwd     = "/work/tree/T-1"
)

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	tm, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatal(err)
	}
	return tm
}

func window30(t *testing.T) (time.Time, time.Time) {
	t.Helper()
	return mustTime(t, winFrom), mustTime(t, winTo)
}

// writeLines writes the lines to path, creating its directory.
func writeLines(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// claudeLine is one Claude Code assistant line, shortened from a real session file.
func claudeLine(ts, msgID string, in, cacheWrite, cacheRead, out int64) string {
	return fmt.Sprintf(`{"parentUuid":"p1","isSidechain":false,"message":{"model":"claude-haiku-5-5","id":%q,"type":"message","role":"assistant","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":%d,"cache_creation_input_tokens":%d,"cache_read_input_tokens":%d,"output_tokens":%d,"service_tier":"standard"}},"uuid":"u-%s","timestamp":%q}`,
		msgID, in, cacheWrite, cacheRead, out, msgID, ts)
}

// piLine is one pi assistant record, shortened from a real session file.
func piLine(id, ts string, in, out, cacheRead, cacheWrite int64) string {
	return fmt.Sprintf(`{"type":"message","id":%q,"parentId":"prev","timestamp":%q,"message":{"role":"assistant","content":[{"type":"text","text":"ok"}],"api":"openai-completions","provider":"kenari","model":"glm","usage":{"input":%d,"output":%d,"cacheRead":%d,"cacheWrite":%d,"totalTokens":1},"stopReason":"stop","timestamp":1794192182803}}`,
		id, ts, in, out, cacheRead, cacheWrite)
}

func TestMeasureClaudeCountsEachCallOnce(t *testing.T) {
	home, claudeDir := t.TempDir(), t.TempDir()
	loc := Locator{Home: home, ClaudeDir: claudeDir}
	dir := filepath.Join(claudeDir, "projects", "-work-tree-T-1")
	from, to := window30(t)
	// msg A is written on three lines with the same usage (one per content block); msg B on one line.
	writeLines(t, filepath.Join(dir, "s1.jsonl"),
		claudeLine("2026-11-09T05:10:05Z", "msg_A", 2, 1500, 50718, 322),
		claudeLine("2026-11-09T05:10:05Z", "msg_A", 2, 1500, 50718, 322),
		claudeLine("2026-11-09T05:10:05Z", "msg_A", 2, 1500, 50718, 322),
		claudeLine("2026-11-09T05:10:29Z", "msg_B", 2, 3849, 64262, 659),
		claudeLine("2026-11-09T04:59:59Z", "msg_old", 100, 100, 100, 100),
	)
	got, err := loc.Measure("claude", cwd, from, to)
	if err != nil {
		t.Fatal(err)
	}
	want := Tokens{Calls: 2, Input: 4, Output: 981, CacheRead: 114980, CacheWrite: 5349}
	if got != want {
		t.Errorf("Measure = %+v, want %+v", got, want)
	}
}

func TestMeasurePiSumsUsage(t *testing.T) {
	home := t.TempDir()
	loc := Locator{Home: home, ClaudeDir: t.TempDir()}
	dir := filepath.Join(home, ".pi", "agent", "sessions", "--work-tree-T-1--")
	from, to := window30(t)
	writeLines(t, filepath.Join(dir, "2026-11-09T05-10-00_s1.jsonl"),
		`{"type":"session","version":3,"id":"s1","timestamp":"2026-11-09T05:09:00.000Z","cwd":"/work/tree/T-1"}`,
		`{"type":"message","id":"u1","parentId":null,"timestamp":"2026-11-09T05:10:00.000Z","message":{"role":"user","content":"go"}}`,
		piLine("a1", "2026-11-09T05:10:01.000Z", 10, 5, 1, 2),
		piLine("a2", "2026-11-09T05:10:09.000Z", 7, 3, 4, 0),
	)
	got, err := loc.Measure("pi", cwd, from, to)
	if err != nil {
		t.Fatal(err)
	}
	want := Tokens{Calls: 2, Input: 17, Output: 8, CacheRead: 5, CacheWrite: 2}
	if got != want {
		t.Errorf("Measure = %+v, want %+v", got, want)
	}
}

func TestMeasurePiUsageUnderTopLevel(t *testing.T) {
	home := t.TempDir()
	loc := Locator{Home: home, ClaudeDir: t.TempDir()}
	dir := filepath.Join(home, ".pi", "agent", "sessions", "--work-tree-T-1--")
	from, to := window30(t)
	writeLines(t, filepath.Join(dir, "s.jsonl"),
		`{"type":"message","id":"top1","timestamp":"2026-11-09T05:10:00Z","usage":{"input":3,"output":4,"cacheRead":5,"cacheWrite":6}}`,
	)
	got, err := loc.Measure("pi", cwd, from, to)
	if err != nil {
		t.Fatal(err)
	}
	want := Tokens{Calls: 1, Input: 3, Output: 4, CacheRead: 5, CacheWrite: 6}
	if got != want {
		t.Errorf("Measure = %+v, want %+v", got, want)
	}
}

func TestWindowIsInclusiveAtBothEnds(t *testing.T) {
	home := t.TempDir()
	loc := Locator{Home: home, ClaudeDir: t.TempDir()}
	dir := filepath.Join(home, ".pi", "agent", "sessions", "--work-tree-T-1--")
	from, to := window30(t)
	writeLines(t, filepath.Join(dir, "b.jsonl"),
		piLine("before", "2026-11-09T04:59:59.999999999Z", 1000, 1000, 1000, 1000),
		piLine("atFrom", "2026-11-09T05:00:00Z", 1, 0, 0, 0),
		piLine("atTo", "2026-11-09T05:30:00Z", 10, 0, 0, 0),
		piLine("after", "2026-11-09T05:30:00.000000001Z", 1000, 1000, 1000, 1000),
	)
	got, err := loc.Measure("pi", cwd, from, to)
	if err != nil {
		t.Fatal(err)
	}
	want := Tokens{Calls: 2, Input: 11}
	if got != want {
		t.Errorf("Measure = %+v, want %+v", got, want)
	}
}

func TestOnlyFilesWithCallsInWindowCount(t *testing.T) {
	home := t.TempDir()
	loc := Locator{Home: home, ClaudeDir: t.TempDir()}
	dir := filepath.Join(home, ".pi", "agent", "sessions", "--work-tree-T-1--")
	from, to := window30(t)
	// A cancelled run in the same directory, a day earlier, must not mix in.
	writeLines(t, filepath.Join(dir, "cancelled.jsonl"),
		piLine("old1", "2026-11-08T10:00:00Z", 900, 900, 900, 900),
		piLine("old2", "2026-11-08T10:00:05Z", 900, 900, 900, 900),
	)
	writeLines(t, filepath.Join(dir, "current.jsonl"),
		piLine("new1", "2026-11-09T05:12:00Z", 5, 6, 7, 8),
	)
	got, err := loc.Measure("pi", cwd, from, to)
	if err != nil {
		t.Fatal(err)
	}
	want := Tokens{Calls: 1, Input: 5, Output: 6, CacheRead: 7, CacheWrite: 8}
	if got != want {
		t.Errorf("Measure = %+v, want %+v", got, want)
	}
}

func TestSameCallInTwoFilesCountsOnce(t *testing.T) {
	home := t.TempDir()
	claudeDir := t.TempDir()
	loc := Locator{Home: home, ClaudeDir: claudeDir}
	dir := filepath.Join(claudeDir, "projects", "-work-tree-T-1")
	from, to := window30(t)
	line := claudeLine("2026-11-09T05:10:05Z", "msg_X", 2, 10, 20, 30)
	writeLines(t, filepath.Join(dir, "first.jsonl"), line)
	writeLines(t, filepath.Join(dir, "resumed.jsonl"), line)
	got, err := loc.Measure("claude", cwd, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if got.Calls != 1 || got.Output != 30 {
		t.Errorf("Measure = %+v, want one call with output 30", got)
	}
}

func TestMalformedLinesAreSkipped(t *testing.T) {
	claudeDir := t.TempDir()
	loc := Locator{Home: t.TempDir(), ClaudeDir: claudeDir}
	dir := filepath.Join(claudeDir, "projects", "-work-tree-T-1")
	from, to := window30(t)
	writeLines(t, filepath.Join(dir, "bad.jsonl"),
		"not json at all",
		"",
		`{"message":{"id":"m1","usage":{"input_tokens":`,
		`{"message":{"id":"m2","usage":"oops"}}`,
		`{"timestamp":123,"message":{"id":"m3","usage":{"input_tokens":9,"output_tokens":9}}}`,
		`[1,2,3]`,
		claudeLine("2026-11-09T05:10:05Z", "msg_good", 4, 0, 0, 5),
	)
	got, err := loc.Measure("claude", cwd, from, to)
	if err != nil {
		t.Fatalf("Measure failed on malformed lines: %v", err)
	}
	want := Tokens{Calls: 1, Input: 4, Output: 5}
	if got != want {
		t.Errorf("Measure = %+v, want %+v", got, want)
	}
}

func TestRecordWithoutTimestampUsesFileModTime(t *testing.T) {
	from, to := window30(t)
	noTimestamp := `{"type":"message","id":"n1","message":{"role":"assistant","usage":{"input":7,"output":1,"cacheRead":0,"cacheWrite":0}}}`
	unparsable := `{"type":"message","id":"n2","timestamp":"yesterday","message":{"role":"assistant","usage":{"input":11,"output":2,"cacheRead":0,"cacheWrite":0}}}`
	tests := []struct {
		name  string
		mtime time.Time
		want  Tokens
	}{
		{name: "inside window", mtime: mustTime(t, "2026-11-09T05:20:00Z"), want: Tokens{Calls: 2, Input: 18, Output: 3}},
		{name: "outside window", mtime: mustTime(t, "2026-11-08T05:20:00Z"), want: Tokens{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			loc := Locator{Home: home, ClaudeDir: t.TempDir()}
			path := filepath.Join(home, ".pi", "agent", "sessions", "--work-tree-T-1--", "s.jsonl")
			writeLines(t, path, noTimestamp, unparsable)
			if err := os.Chtimes(path, tc.mtime, tc.mtime); err != nil {
				t.Fatal(err)
			}
			got, err := loc.Measure("pi", cwd, from, to)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("Measure = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestMissingDirectoryIsAnError(t *testing.T) {
	loc := Locator{Home: t.TempDir(), ClaudeDir: t.TempDir()}
	from, to := window30(t)
	for _, name := range []string{"claude", "pi"} {
		got, err := loc.Measure(name, cwd, from, to)
		if err == nil {
			t.Fatalf("%s: Measure on a missing directory returned no error, tokens %+v", name, got)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: error %v does not wrap fs.ErrNotExist", name, err)
		}
		if !strings.Contains(err.Error(), name+" session directory") {
			t.Errorf("%s: error %q does not name the directory", name, err)
		}
	}
}

func TestEmptyDirectoryIsZeroWithoutError(t *testing.T) {
	claudeDir := t.TempDir()
	loc := Locator{Home: t.TempDir(), ClaudeDir: claudeDir}
	if err := os.MkdirAll(filepath.Join(claudeDir, "projects", "-work-tree-T-1"), 0o755); err != nil {
		t.Fatal(err)
	}
	from, to := window30(t)
	got, err := loc.Measure("claude", cwd, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if got != (Tokens{}) {
		t.Errorf("Measure = %+v, want zero", got)
	}
}

func TestUnsupportedHarnessIsAnError(t *testing.T) {
	loc := Locator{Home: t.TempDir(), ClaudeDir: t.TempDir()}
	from, to := window30(t)
	for _, name := range []string{"codex", "opencode", "omp", "unknown"} {
		got, err := loc.Measure(name, cwd, from, to)
		if err == nil || !strings.Contains(err.Error(), "not supported yet") {
			t.Errorf("%s: error = %v, want a not supported yet error", name, err)
		}
		if got != (Tokens{}) {
			t.Errorf("%s: tokens = %+v, want zero with the error", name, got)
		}
	}
}

func TestEmptyCwdIsAnError(t *testing.T) {
	loc := Locator{Home: t.TempDir(), ClaudeDir: t.TempDir()}
	from, to := window30(t)
	if _, err := loc.Measure("claude", "", from, to); err == nil {
		t.Error("Measure with empty cwd returned no error")
	}
}

func TestDefaultsUseHomeAndClaudeConfigDir(t *testing.T) {
	from, to := window30(t)
	home := t.TempDir()
	line := claudeLine("2026-11-09T05:10:05Z", "msg_D", 1, 0, 0, 1)

	t.Run("claude dir defaults to home .claude", func(t *testing.T) {
		t.Setenv("CLAUDE_CONFIG_DIR", "")
		writeLines(t, filepath.Join(home, ".claude", "projects", "-work-tree-T-1", "s.jsonl"), line)
		got, err := Locator{Home: home}.Measure("claude", cwd, from, to)
		if err != nil || got.Calls != 1 {
			t.Errorf("Measure = %+v, %v; want one call", got, err)
		}
	})

	t.Run("CLAUDE_CONFIG_DIR wins over home", func(t *testing.T) {
		cfg := t.TempDir()
		t.Setenv("CLAUDE_CONFIG_DIR", cfg)
		writeLines(t, filepath.Join(cfg, "projects", "-work-tree-T-1", "s.jsonl"), line, line)
		got, err := Locator{Home: home}.Measure("claude", cwd, from, to)
		if err != nil || got.Calls != 1 {
			t.Errorf("Measure = %+v, %v; want one call from CLAUDE_CONFIG_DIR", got, err)
		}
	})
}

func TestSessionDirNames(t *testing.T) {
	loc := Locator{Home: "/h", ClaudeDir: "/c"}
	tests := []struct {
		name string
		fn   func(Locator, string) string
		cwd  string
		want string
	}{
		{
			name: "pi unix path",
			fn:   piSessionDir,
			cwd:  "/Users/u/VSCode/anjir2/.rig/wt/T-17",
			want: "--Users-u-VSCode-anjir2-.rig-wt-T-17--",
		},
		{
			name: "claude unix path",
			fn:   claudeSessionDir,
			cwd:  "/Users/u/VSCode/anjir2/.rig/wt/T-17",
			want: "-Users-u-VSCode-anjir2--rig-wt-T-17",
		},
		{
			name: "pi underscore and space",
			fn:   piSessionDir,
			cwd:  "/Users/u/my_app/work tree/T-17",
			want: "--Users-u-my_app-work tree-T-17--",
		},
		{
			name: "claude underscore and space",
			fn:   claudeSessionDir,
			cwd:  "/Users/u/my_app/work tree/T-17",
			want: "-Users-u-my-app-work-tree-T-17",
		},
		{
			name: "pi windows path",
			fn:   piSessionDir,
			cwd:  `C:\Users\u\app`,
			want: "--C--Users-u-app--",
		},
		{
			name: "claude windows path",
			fn:   claudeSessionDir,
			cwd:  `C:\Users\u\app`,
			want: "C--Users-u-app",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := filepath.Base(tc.fn(loc, tc.cwd)); got != tc.want {
				t.Errorf("session directory name = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestNoHomeIsAnError(t *testing.T) {
	testenv.Home(t, "")
	from, to := window30(t)
	_, err := (Locator{}).Measure("claude", cwd, from, to)
	if err == nil || !strings.Contains(err.Error(), "home directory") {
		t.Errorf("error = %v, want a home directory error", err)
	}
}
