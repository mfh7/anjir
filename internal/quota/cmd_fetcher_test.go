package quota

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

// TestParseCmdLines: the two window forms, blank lines, resets and every
// error class of a command's output.
func TestParseCmdLines(t *testing.T) {
	got, err := parseCmdLines("window=5h used_pct=12.5 resets=2026-12-01T00:00:00+02:00\n\n  window=1wk used=30 limit=200 resets=-\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []Line{
		{Window: "5h", UsedPct: 12.5, HasUsedPct: true, Resets: time.Date(2026, 11, 30, 22, 0, 0, 0, time.UTC)},
		{Window: "1wk", Used: 30, Limit: 200, HasUsed: true},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("lines = %+v, want %+v", got, want)
	}
	for _, tc := range []struct{ out, want string }{
		{"", "no window line"},
		{"\n \n", "no window line"},
		{"window=5h", "line 1: want used_pct, or used with limit"},
		{"used_pct=1", `line 1: window "": want letters, digits, '.', '_' and '-'`},
		{"window=5h used_pct=1 state=ok", `line 1: unknown key "state": want window, used_pct, used, limit or resets`},
		{"window=5h used_pct=1 used_pct=2", `line 1: key "used_pct" twice`},
		{"window=5h used_pct", `line 1: "used_pct": want key=value`},
		{"window=5h used_pct=", `line 1: "used_pct=": want key=value`},
		{"window=a/b used_pct=1", `line 1: window "a/b": want letters, digits, '.', '_' and '-'`},
		{"\nwindow=5h used_pct=101", `line 2: used_pct "101": want a number from 0 to 100`},
		{"window=5h used_pct=-1", `line 1: used_pct "-1": want a number from 0 to 100`},
		{"window=5h used_pct=NaN", `line 1: used_pct "NaN": want a number from 0 to 100`},
		{"window=5h used_pct=abc", `line 1: used_pct "abc": want a number from 0 to 100`},
		{"window=5h used=1", "line 1: want used_pct, or used with limit"},
		{"window=5h used_pct=1 used=1 limit=2", "line 1: want used_pct, or used with limit"},
		{"window=5h used=1 limit=0", `line 1: used "1" limit "0": want whole numbers, limit above 0`},
		{"window=5h used=1.5 limit=2", `line 1: used "1.5" limit "2": want whole numbers, limit above 0`},
		{"window=5h used_pct=1 resets=tomorrow", `line 1: resets "tomorrow": want an RFC 3339 time or -`},
		{"window=5h used_pct=1 resets=9999-12-31T23:00:00-02:00", `line 1: resets "9999-12-31T23:00:00-02:00": want an RFC 3339 time or -`},
	} {
		if _, err := parseCmdLines(tc.out); err == nil || err.Error() != tc.want {
			t.Errorf("%q: err %v, want %q", tc.out, err, tc.want)
		}
	}
}

// TestCmdLinesErrorLine: the error= line form and every case that refuses it.
func TestCmdLinesErrorLine(t *testing.T) {
	for _, tc := range []struct {
		name        string
		out         string
		wantExpired bool
		wantNoKey   bool
		wantNotSub  bool
		wantNames   bool
	}{
		{"login expired", "\n\nerror=login-expired\n\n", true, false, false, false},
		{"no key", "\n  error=no-key  \n\n", false, true, false, false},
		{"not subscribed", "error=not-subscribed\n", false, false, true, false},
		{"another value", "error=rate-limited\n", false, false, false, true},
		{"empty value", "error=\n", false, false, false, true},
		{"two error lines", "error=login-expired\nerror=no-key\n", false, false, false, false},
		{"window before", "window=5h used_pct=1\nerror=login-expired\n", false, false, false, false},
		{"window after", "error=no-key\nwindow=5h used_pct=1\n", false, false, false, false},
		{"another key on the line", "error=no-key resets=-\n", false, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines, err := parseCmdLines(tc.out)
			if err == nil || lines != nil {
				t.Fatalf("parseCmdLines(%q) = %+v, %v; want nil lines and an error", tc.out, lines, err)
			}
			if got := errors.Is(err, ErrLoginExpired); got != tc.wantExpired {
				t.Errorf("errors.Is(err, ErrLoginExpired) = %v, want %v (err %v)", got, tc.wantExpired, err)
			}
			if got := errors.Is(err, ErrNoKey); got != tc.wantNoKey {
				t.Errorf("errors.Is(err, ErrNoKey) = %v, want %v (err %v)", got, tc.wantNoKey, err)
			}
			if got := errors.Is(err, ErrNotSubscribed); got != tc.wantNotSub {
				t.Errorf("errors.Is(err, ErrNotSubscribed) = %v, want %v (err %v)", got, tc.wantNotSub, err)
			}
			if tc.wantNames {
				for _, want := range []string{"login-expired", "no-key", "not-subscribed"} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("err %q does not name %q", err, want)
					}
				}
			}
		})
	}
}

// TestParseCmdLinesNotSubscribed: the single error=not-subscribed line wraps the
// ended-subscription sentinel; with a second line, or another key on the line,
// it is refused as any other malformed output.
func TestParseCmdLinesNotSubscribed(t *testing.T) {
	lines, err := parseCmdLines("\n  error=not-subscribed  \n\n")
	if err == nil || lines != nil {
		t.Fatalf("parseCmdLines = %+v, %v; want nil lines and the sentinel", lines, err)
	}
	if !errors.Is(err, ErrNotSubscribed) || errors.Is(err, ErrLoginExpired) || errors.Is(err, ErrNoKey) {
		t.Fatalf("err %v, want wrapped ErrNotSubscribed only", err)
	}

	for _, tc := range []struct {
		name string
		out  string
		want string
	}{
		{"a second line", "error=not-subscribed\nerror=no-key\n", "error= must be the only line"},
		{"a window line", "error=not-subscribed\nwindow=5h used_pct=1\n", "error= must be the only line"},
		{"another key", "error=not-subscribed resets=-\n", "error= must be the only key on its line"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines, err := parseCmdLines(tc.out)
			if err == nil || lines != nil || errors.Is(err, ErrNotSubscribed) {
				t.Fatalf("parseCmdLines(%q) = %+v, %v; want a refusal that is not the sentinel", tc.out, lines, err)
			}
			if err.Error() != tc.want {
				t.Errorf("err %q, want %q", err, tc.want)
			}
		})
	}

	// The unknown-value error names all three values.
	if _, err := parseCmdLines("error=rate-limited\n"); err == nil {
		t.Fatal("unknown value: want an error")
	} else {
		for _, want := range []string{"login-expired", "no-key", "not-subscribed"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("err %q does not name %q", err, want)
			}
		}
	}
}

// TestCmdProviderErrorReason: a command provider's error= line reaches Read and
// the machine reason; not-subscribed reads as the ended reading, and a failed
// command keeps reason=error.
func TestCmdProviderErrorReason(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot start a shell script by name")
	}
	for _, tc := range []struct {
		name      string
		body      string
		wantLine  string
		wantErr   error
		wantEnded bool
	}{
		{
			name:     "login expired",
			body:     "echo error=login-expired\n",
			wantLine: "lane=acme account=cmd window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=login-expired",
			wantErr:  ErrLoginExpired,
		},
		{
			name:      "not subscribed",
			body:      "echo error=not-subscribed\n",
			wantLine:  "lane=acme account=cmd window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=not-subscribed",
			wantEnded: true,
		},
		{
			name:     "failed command",
			body:     "echo error=login-expired\nexit 3\n",
			wantLine: "lane=acme account=cmd window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=error",
		},
		{
			name:     "not-subscribed line, failed command",
			body:     "echo error=not-subscribed\nexit 3\n",
			wantLine: "lane=acme account=cmd window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=error",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetInactiveNotes()
			home := t.TempDir()
			script := writeQuotaScript(t, home, tc.body)
			writeQuotaFile(t, home, fmt.Sprintf("[provider.acme]\nlane = \"acme\"\ncmd = %q\n", script))
			var notes []string
			b := NewBuiltin(home, loadSettingsFor(t, home))
			b.StaleNote = func(note string) { notes = append(notes, note) }
			_, checked, err := b.Read(context.Background(), config.Lane{Harness: "pi", Model: "acme/m1"})
			if !checked {
				t.Fatalf("Read: checked = false, want true")
			}
			if tc.wantEnded {
				if err != nil {
					t.Fatalf("Read: err %v, want the ended reading with no error", err)
				}
				// The note names the command provider once.
				if _, _, err := b.Read(context.Background(), config.Lane{Harness: "pi", Model: "acme/m1"}); err != nil {
					t.Fatalf("second read: %v", err)
				}
				want := "quota: acme: subscription not active; read as 0 percent left"
				if len(notes) != 1 || notes[0] != want {
					t.Fatalf("notes = %q, want one %q", notes, want)
				}
			} else if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) || errors.Is(err, ErrNoKey) {
					t.Fatalf("Read: err %v, want wrapped %v only", err, tc.wantErr)
				}
			} else if err == nil || errors.Is(err, ErrLoginExpired) || errors.Is(err, ErrNoKey) || errors.Is(err, ErrNotSubscribed) {
				t.Fatalf("Read: err %v, want an error that wraps no sentinel", err)
			}
			var lines []string
			for _, l := range b.Machine(context.Background()) {
				if l.Lane == "acme" {
					lines = append(lines, l.String())
				}
			}
			if want := []string{tc.wantLine}; !slices.Equal(lines, want) {
				t.Errorf("acme lines = %q, want %q", lines, want)
			}
		})
	}
}

// writeQuotaScript writes an executable /bin/sh script under dir.
func writeQuotaScript(t *testing.T, dir, body string) string {
	t.Helper()
	path := filepath.Join(dir, "quota-acme")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// countingScript is a quota command that appends "x" to count on each run and
// prints one window named after ANJIR_QUOTA_PROVIDER and ANJIR_QUOTA_LANE.
func countingScript(t *testing.T, dir, count string) string {
	t.Helper()
	return writeQuotaScript(t, dir, fmt.Sprintf("echo x >> %q\n"+
		"printf 'window=%%s used_pct=25 resets=2099-01-01T00:00:00Z\\n' \"$ANJIR_QUOTA_PROVIDER-$ANJIR_QUOTA_LANE\"\n", count))
}

// TestNewBuiltinReadsCmdProvider: a quota.toml command provider runs once for
// Read and Machine, on its lane after v1's four; a failing one is a failed line.
func TestNewBuiltinReadsCmdProvider(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot start a shell script by name")
	}
	home := t.TempDir()
	count := filepath.Join(home, "count")
	script := countingScript(t, home, count)
	writeQuotaFile(t, home, fmt.Sprintf("[provider.acme]\nlane = \"acme\"\ncmd = %q\n", script))
	b := NewBuiltin(home, loadSettingsFor(t, home))

	r, checked, err := b.Read(context.Background(), config.Lane{Harness: "pi", Model: "acme/m1"})
	if err != nil || !checked || r.Percent != 75 || !r.HasReset || !r.Reset.Equal(time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("Read: %+v %v %v; want 75 left, reset 2099-01-01", r, checked, err)
	}
	var lanes, acme []string
	for _, l := range b.Machine(context.Background()) {
		if !slices.Contains(lanes, l.Lane) {
			lanes = append(lanes, l.Lane)
		}
		if l.Lane == "acme" {
			acme = append(acme, fmt.Sprintf("%s %s %g %s %s", l.Account, l.Window, l.UsedPct, l.Source, l.State))
		}
	}
	if want := []string{"claude", "openai", "kenari", "zai", "acme"}; !slices.Equal(lanes, want) {
		t.Errorf("lanes = %v, want %v", lanes, want)
	}
	if want := []string{"cmd acme-acme 25 cmd ok"}; !slices.Equal(acme, want) {
		t.Errorf("acme lines = %q, want %q", acme, want)
	}
	if data, err := os.ReadFile(count); err != nil || strings.Count(string(data), "x") != 1 {
		t.Errorf("command runs = %q (%v), want one for Read and Machine", data, err)
	}

	writeQuotaScript(t, home, "echo boom >&2\nexit 3\n")
	b = NewBuiltin(home, loadSettingsFor(t, home))
	var failed []string
	for _, l := range b.Machine(context.Background()) {
		if l.Lane == "acme" {
			failed = append(failed, l.String())
		}
	}
	if len(failed) != 1 || !strings.HasPrefix(failed[0], "lane=acme account=cmd window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=") {
		t.Errorf("failing command: lines %q, want one failed line on account cmd", failed)
	}
}

// TestTableFetchersCmdReplacesBuiltin: a command table that replaces a
// built-in provider gets the command fetcher, not the built-in wrapper.
func TestTableFetchersCmdReplacesBuiltin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot start a shell script by name")
	}
	ps, err := provtable.Defaults()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	ps["kenari"] = provtable.Provider{Name: "kenari", Lane: "kenari", Cmd: writeQuotaScript(t, home, "echo window=1wk used_pct=40\n")}
	lines, err := tableFetchers(home, ps, nil)["kenari"](context.Background(), Credential{Account: "cmd"})
	if err != nil || len(lines) != 1 || lines[0].Lane != "kenari" || lines[0].Window != "1wk" || lines[0].UsedPct != 40 || lines[0].Source != "cmd" {
		t.Fatalf("kenari: %+v %v; want one cmd line", lines, err)
	}
}
