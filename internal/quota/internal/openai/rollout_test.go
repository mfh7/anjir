package openai

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
)

// writeRollout writes one rollout file under sessions/2026/11/day and returns
// its path.
func writeRollout(t *testing.T, sessions, day, name string, lines ...string) string {
	t.Helper()
	dir := filepath.Join(sessions, "2026", "11", day)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	path := filepath.Join(dir, name)
	body := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func setMtime(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
}

func rolloutLine(limits string) string {
	return `{"payload":{"rate_limits":` + limits + `}}`
}

func TestRolloutNewestUsable(t *testing.T) {
	sessions := t.TempDir()
	oldPath := writeRollout(t, sessions, "20", "rollout-old.jsonl",
		rolloutLine(`{"primary":{"used_percent":5},"secondary":{"used_percent":6}}`))
	setMtime(t, oldPath, time.Date(2026, 11, 22, 1, 0, 0, 0, time.UTC))

	pad := `{"note":"` + strings.Repeat("x", 200<<10) + `"}`
	newPath := writeRollout(t, sessions, "21", "rollout-new.jsonl",
		pad,
		`{"rate_limits":`,
		`{"payload":"rate_limits"}`,
		rolloutLine(`{"secondary":{"used_percent":7}}`),
		rolloutLine(`{"secondary":{"used_percent":11},"primary":{"used_percent":10,"resets_at":1796083200}}`),
		rolloutLine(`{"primary":{"used_percent":20,"resets_at":1796083200},"secondary":{"used_percent":21,"resets_at":1796083200}}`),
	)
	newMtime := time.Date(2026, 11, 22, 4, 0, 0, 750_000_000, time.UTC)
	setMtime(t, newPath, newMtime)

	windows, readAt, err := ReadRollout(sessions)
	if err != nil {
		t.Fatalf("ReadRollout: %v", err)
	}
	if want := newMtime.Truncate(time.Second); !readAt.Equal(want) {
		t.Errorf("ReadAt = %v, want %v", readAt, want)
	}
	if len(windows) != 2 {
		t.Fatalf("windows = %+v, want 2", windows)
	}
	if w := windows[0]; w.Name != "5h" || w.UsedPct != 20 {
		t.Errorf("first window = %+v, want 5h 20 (the last rate_limits line wins)", w)
	}
	if w := windows[1]; w.Name != "1wk" || w.UsedPct != 21 {
		t.Errorf("second window = %+v, want 1wk 21", w)
	}
	if want := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC); !windows[0].Resets.Equal(want) {
		t.Errorf("5h Resets = %v, want %v", windows[0].Resets, want)
	}
}

func TestRolloutWindowNames(t *testing.T) {
	cases := []struct{ name, minutes, primary, secondary string }{
		{"absent", "", "5h", "1wk"},
		{"null", `,"window_minutes":null`, "5h", "1wk"},
		{"zero", `,"window_minutes":0`, "5h", "1wk"},
		{"false", `,"window_minutes":false`, "5h", "1wk"},
		{"month", `,"window_minutes":43200`, "1mo", "1mo"},
		{"day", `,"window_minutes":1440`, "1d", "1d"},
		{"two hours", `,"window_minutes":120`, "2hr", "2hr"},
		{"ninety minutes", `,"window_minutes":90`, "90min", "90min"},
		{"truncated", `,"window_minutes":300.7`, "5h", "5h"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sessions := t.TempDir()
			writeRollout(t, sessions, "01", "rollout-x.jsonl", rolloutLine(
				`{"primary":{"used_percent":10`+c.minutes+`},"secondary":{"used_percent":20`+c.minutes+`}}`))

			windows, _, err := ReadRollout(sessions)
			if err != nil {
				t.Fatalf("ReadRollout: %v", err)
			}
			if len(windows) != 2 {
				t.Fatalf("windows = %+v, want 2", windows)
			}
			if windows[0].Name != c.primary || windows[1].Name != c.secondary {
				t.Errorf("names = [%s %s], want [%s %s]",
					windows[0].Name, windows[1].Name, c.primary, c.secondary)
			}
		})
	}

	// A window length that is not a JSON number makes the file unusable, so
	// only an older file could still answer.
	t.Run("string minutes skips the file", func(t *testing.T) {
		sessions := t.TempDir()
		writeRollout(t, sessions, "01", "rollout-x.jsonl",
			rolloutLine(`{"primary":{"used_percent":10,"window_minutes":"300"}}`))

		windows, _, err := ReadRollout(sessions)
		if windows != nil {
			t.Errorf("windows = %+v, want none", windows)
		}
		if err == nil || err.Error() != "no codex rollout with rate_limits" {
			t.Fatalf("err = %v, want the no-rollout error", err)
		}
	})
}

func TestRolloutParseErrorWins(t *testing.T) {
	t.Run("older file answers for a broken newer one", func(t *testing.T) {
		sessions := t.TempDir()
		oldPath := writeRollout(t, sessions, "01", "rollout-old.jsonl",
			rolloutLine(`{"primary":{"used_percent":5}}`))
		setMtime(t, oldPath, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
		newPath := writeRollout(t, sessions, "02", "rollout-new.jsonl",
			rolloutLine(`{"primary":{"resets_at":1}}`))
		setMtime(t, newPath, time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC))

		windows, _, err := ReadRollout(sessions)
		if err != nil {
			t.Fatalf("ReadRollout: %v", err)
		}
		if len(windows) != 1 || windows[0].Name != "5h" || windows[0].UsedPct != 5 {
			t.Errorf("windows = %+v, want the older file's 5h 5", windows)
		}
	})

	cases := []struct{ name, limits, want string }{
		{"used_percent missing", `{"primary":{"resets_at":1}}`, "rollout used_percent is missing"},
		{"primary is a number", `{"primary":5}`, "rollout window is not an object"},
		{"resets_at is a string", `{"primary":{"used_percent":10,"resets_at":"x"}}`, "timestamp is not representable"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sessions := t.TempDir()
			writeRollout(t, sessions, "01", "rollout-x.jsonl", rolloutLine(c.limits))

			_, _, err := ReadRollout(sessions)
			if !errors.Is(err, httpget.ErrShape) {
				t.Fatalf("err = %v, want ErrShape", err)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %q, want it to hold %q", err, c.want)
			}
		})
	}

	t.Run("no rollout file", func(t *testing.T) {
		for name, dir := range map[string]string{
			"empty sessions dir":   t.TempDir(),
			"missing sessions dir": filepath.Join(t.TempDir(), "absent"),
		} {
			t.Run(name, func(t *testing.T) {
				_, _, err := ReadRollout(dir)
				if err == nil || err.Error() != "no codex rollout with rate_limits" {
					t.Fatalf("err = %v, want exactly the no-rollout error", err)
				}
				if errors.Is(err, httpget.ErrShape) {
					t.Errorf("err is an ErrShape, want a plain error")
				}
			})
		}
	})
}

func TestRolloutOnlyTwentyNewest(t *testing.T) {
	sessions := t.TempDir()
	base := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 21; i++ {
		name := fmt.Sprintf("rollout-%02d.jsonl", i)
		var line string
		if i == 0 {
			line = rolloutLine(`{"primary":{"used_percent":5}}`)
		} else {
			line = `{"payload":{}}`
		}
		path := writeRollout(t, sessions, "01", name, line)
		setMtime(t, path, base.Add(time.Duration(i)*time.Minute))
	}

	// Only the oldest file is usable, and v1 reads at most the 20 newest.
	_, _, err := ReadRollout(sessions)
	if err == nil || err.Error() != "no codex rollout with rate_limits" {
		t.Fatalf("err = %v, want the no-rollout error", err)
	}
}

func TestRolloutNullWindow(t *testing.T) {
	t.Run("null secondary gives the primary window", func(t *testing.T) {
		sessions := t.TempDir()
		writeRollout(t, sessions, "01", "rollout-x.jsonl", rolloutLine(
			`{"primary":{"used_percent":10,"window_minutes":1440},"secondary":null}`))

		windows, _, err := ReadRollout(sessions)
		if err != nil {
			t.Fatalf("ReadRollout: %v", err)
		}
		if len(windows) != 1 {
			t.Fatalf("windows = %+v, want 1", windows)
		}
		if w := windows[0]; w.Name != "1d" || w.UsedPct != 10 {
			t.Errorf("window = %+v, want 1d 10", w)
		}
	})

	t.Run("both null in newest falls back to older file", func(t *testing.T) {
		sessions := t.TempDir()
		oldPath := writeRollout(t, sessions, "01", "rollout-old.jsonl",
			rolloutLine(`{"primary":{"used_percent":5}}`))
		setMtime(t, oldPath, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
		newPath := writeRollout(t, sessions, "02", "rollout-new.jsonl",
			rolloutLine(`{"primary":null,"secondary":null}`))
		setMtime(t, newPath, time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC))

		windows, _, err := ReadRollout(sessions)
		if err != nil {
			t.Fatalf("ReadRollout: %v", err)
		}
		if len(windows) != 1 || windows[0].Name != "5h" || windows[0].UsedPct != 5 {
			t.Errorf("windows = %+v, want the older file's 5h 5", windows)
		}
	})

	t.Run("both null in only file gives no-rollout error", func(t *testing.T) {
		sessions := t.TempDir()
		writeRollout(t, sessions, "01", "rollout-x.jsonl",
			rolloutLine(`{"primary":null,"secondary":null}`))

		_, _, err := ReadRollout(sessions)
		if err == nil || err.Error() != "no codex rollout with rate_limits" {
			t.Fatalf("err = %v, want the no-rollout error", err)
		}
	})

	t.Run("number secondary still fails", func(t *testing.T) {
		sessions := t.TempDir()
		writeRollout(t, sessions, "01", "rollout-x.jsonl",
			rolloutLine(`{"primary":{"used_percent":10},"secondary":5}`))

		_, _, err := ReadRollout(sessions)
		if !errors.Is(err, httpget.ErrShape) {
			t.Fatalf("err = %v, want ErrShape", err)
		}
		if !strings.Contains(err.Error(), "rollout window is not an object") {
			t.Errorf("err = %q, want the not-an-object error", err)
		}
	})
}

func TestRolloutErrorHidesContent(t *testing.T) {
	sessions := t.TempDir()
	writeRollout(t, sessions, "01", "rollout-x.jsonl",
		`{"payload":{"data":"secret-line-text","rate_limits":{"primary":"secret-line-text","note":"secret-line-text"}}}`)

	_, _, err := ReadRollout(sessions)
	if err == nil {
		t.Fatal("ReadRollout succeeded, want the primary shape error")
	}
	if !errors.Is(err, httpget.ErrShape) {
		t.Errorf("err = %v, want ErrShape", err)
	}
	if strings.Contains(err.Error(), "secret-line-text") {
		t.Errorf("err = %q leaks a line value", err)
	}
}
