package herdr

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

const typedLinePrefix = `powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "`

// hostileWindowsArgs returns the argument shapes the Windows script must
// carry unchanged, shared by the script text test and the Windows round trip.
func hostileWindowsArgs() []string {
	return []string{
		`it's`,
		`say "a b"`,
		`"quoted word" then text`,
		"line1\nline2",
		"tab\there",
		"cost $5 `now` 100%",
		"grüße",
		"",
		`C:\a b\`,
		`C:\ab\`,
		`C:\Program Files\app`,
		"‘single’ ‚low‛ “double” „low“",
	}
}

func scriptPathFromLine(t *testing.T, line string) string {
	t.Helper()
	if !strings.HasPrefix(line, typedLinePrefix) || !strings.HasSuffix(line, `"`) {
		t.Fatalf("typed line = %q, want the launcher line with a quoted script path", line)
	}
	path := strings.TrimSuffix(strings.TrimPrefix(line, typedLinePrefix), `"`)
	if !strings.HasSuffix(path, ".ps1") {
		t.Fatalf("script path = %q, want a .ps1 file", path)
	}
	return path
}

// runWindowsOK runs argv through the Windows form and returns the script text
// as stored, the script path, the typed line and the fake runner. It also
// checks that RunCommand left argv alone.
func runWindowsOK(t *testing.T, argv []string) (string, string, string, *fakeRunner) {
	t.Helper()
	before := append([]string(nil), argv...)
	c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
	c.form = runFormWindows
	if err := c.RunCommand(context.Background(), "p1", argv); err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	if !equalArgs(argv, before) {
		t.Fatalf("RunCommand changed the caller's argv: got %q, want %q", argv, before)
	}
	if len(f.calls) != 1 || len(f.calls[0]) != 4 || !equalArgs(f.calls[0][:3], []string{"pane", "run", "p1"}) {
		t.Fatalf("calls = %v, want one pane run", f.calls)
	}
	line := f.calls[0][3]
	path := scriptPathFromLine(t, line)
	if want := typedLinePrefix + path + `"`; line != want {
		t.Fatalf("typed line = %q, want %q", line, want)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read script %s: %v", path, err)
	}
	return string(raw), path, line, f
}

func TestWindowsRunScript(t *testing.T) {
	const guardClaude = "$target = Get-Command ([WildcardPattern]::Escape('claude')) -ErrorAction SilentlyContinue | Select-Object -First 1\n" +
		"if ($target -and ($target.Source -match '\\.(cmd|bat)$')) {\n" +
		"    Write-Output '" + windowsCmdRefusedMessage + "'\n" +
		"    exit 1\n" +
		"}\n"

	t.Run("whole script with hostile arguments", func(t *testing.T) {
		testenv.TempDir(t)
		args := hostileWindowsArgs()
		argv := append([]string{"claude"}, args...)
		script, path, _, _ := runWindowsOK(t, argv)

		tokens := []string{
			`'claude'`,
			`'it''s'`,
			`'say \"a b\"'`,
			`'\"quoted word\" then text'`,
			"'line1\nline2'",
			"'tab\there'",
			"'cost $5 `now` 100%'",
			`'grüße'`,
			`'""'`,
			`'C:\a b\\'`,
			`'C:\ab\'`,
			`'C:\Program Files\app'`,
			"'‘‘single’’ ‚‚low‛‛ “double” „low“'",
		}
		want := "\ufeff" + guardClaude + "& " + strings.Join(tokens, " ") + "\n"
		if script != want {
			t.Fatalf("script text:\n got %q\nwant %q", script, want)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) {
			t.Fatalf("script starts % x, want a UTF-8 byte order mark", raw[:min(3, len(raw))])
		}
		if strings.Contains(filepath.Base(path), "claude") {
			t.Fatalf("script name %q holds an agent name", filepath.Base(path))
		}
	})

	t.Run("newline and non-breaking space inside double quotes pass", func(t *testing.T) {
		testenv.TempDir(t)
		script, _, _, _ := runWindowsOK(t, []string{"claude", `"a` + "\n" + `b"`, `"a` + "\u00a0" + `b"`})
		want := "\ufeff" + guardClaude + `& 'claude' '\"a` + "\n" + `b\"' '\"a` + "\u00a0" + `b\"'` + "\n"
		if script != want {
			t.Fatalf("script text:\n got %q\nwant %q", script, want)
		}
	})

	t.Run("trailing backslash with and without whitespace", func(t *testing.T) {
		testenv.TempDir(t)
		script, _, _, _ := runWindowsOK(t, []string{"claude", `C:\a b\`, `C:\ab\`})
		want := "\ufeff" + "& 'claude' 'C:\\a b\\\\' 'C:\\ab\\'\n"
		if script != want {
			t.Fatalf("script text:\n got %q\nwant %q", script, want)
		}
	})

	t.Run("no cmd check for plain and metacharacter arguments", func(t *testing.T) {
		testenv.TempDir(t)
		script, _, _, _ := runWindowsOK(t, []string{"claude", "--model", "m1"})
		if want := "\ufeff& 'claude' '--model' 'm1'\n"; script != want {
			t.Fatalf("script text:\n got %q\nwant %q", script, want)
		}

		testenv.TempDir(t)
		script, _, _, _ = runWindowsOK(t, []string{"claude", "“x”", "$y", "z`", "100%", "'q'", "tab\there"})
		if strings.Contains(script, "Get-Command") {
			t.Fatalf("script has the .cmd check without a newline or double quote:\n%s", script)
		}
		want := "\ufeff& 'claude' '“x”' '$y' 'z`' '100%' '''q''' 'tab\there'\n"
		if script != want {
			t.Fatalf("script text:\n got %q\nwant %q", script, want)
		}
	})

	t.Run("cmd check for a newline and for a double quote", func(t *testing.T) {
		for _, arg := range []string{"line1\nline2", `say "a b"`} {
			testenv.TempDir(t)
			script, _, _, _ := runWindowsOK(t, []string{"claude", arg})
			if !strings.Contains(script, guardClaude) {
				t.Fatalf("script lacks the .cmd check for %q:\n%s", arg, script)
			}
		}
	})

	t.Run("cmd check escapes wildcard characters in the program path", func(t *testing.T) {
		testenv.TempDir(t)
		script, _, _, _ := runWindowsOK(t, []string{`C:\a[1]\tool.cmd`, "line1\nline2"})
		want := "\ufeff" + "$target = Get-Command ([WildcardPattern]::Escape('C:\\a[1]\\tool.cmd')) -ErrorAction SilentlyContinue | Select-Object -First 1\n"
		if !strings.HasPrefix(script, want) {
			t.Fatalf("script starts %q, want %q", script[:min(len(script), len(want))], want)
		}
	})

	t.Run("refuses an argument 5.1 cannot pass", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			argv []string
			pos  string
		}{
			{"first argument", []string{"claude", `"a b"`}, "argv[1]"},
			{"after another argument", []string{"claude", "ok", `"a b"`}, "argv[2]"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				testenv.TempDir(t)
				before := append([]string(nil), tc.argv...)
				c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
				c.form = runFormWindows
				err := c.RunCommand(context.Background(), "p1", tc.argv)
				if err == nil || !strings.Contains(err.Error(), tc.pos) || !strings.Contains(err.Error(), "a b") {
					t.Fatalf("err = %v, want an error naming %s and the argument", err, tc.pos)
				}
				if len(f.calls) != 0 {
					t.Fatalf("runner called %d times, want 0: %v", len(f.calls), f.calls)
				}
				files, _ := filepath.Glob(filepath.Join(os.TempDir(), "anjir2-prompts", "run-*.ps1"))
				if len(files) != 0 {
					t.Fatalf("script files written: %v", files)
				}
				if !equalArgs(tc.argv, before) {
					t.Fatalf("RunCommand changed the caller's argv: got %q, want %q", tc.argv, before)
				}
			})
		}
	})
}

func TestWindowsRunEnv(t *testing.T) {
	tests := []struct {
		name string
		argv []string
		want string
	}{
		{
			"env with TMPDIR sets three variables",
			[]string{"env", "TMPDIR=/tmp/scratch", "claude", "--model", "m1"},
			"$env:TMPDIR = '/tmp/scratch'\n" +
				"$env:TMP = '/tmp/scratch'\n" +
				"$env:TEMP = '/tmp/scratch'\n" +
				"& 'claude' '--model' 'm1'\n",
		},
		{
			"env with TMPDIR and another variable",
			[]string{"env", "TMPDIR=/tmp/s", "CLAUDE_CONFIG_DIR=/home/c", "claude", "p"},
			"$env:TMPDIR = '/tmp/s'\n" +
				"$env:TMP = '/tmp/s'\n" +
				"$env:TEMP = '/tmp/s'\n" +
				"$env:CLAUDE_CONFIG_DIR = '/home/c'\n" +
				"& 'claude' 'p'\n",
		},
		{
			"env without TMPDIR and two variables",
			[]string{"env", "CLAUDE_CONFIG_DIR=/home/c", "FOO=a'b", "claude", "p"},
			"$env:CLAUDE_CONFIG_DIR = '/home/c'\n" +
				"$env:FOO = 'a''b'\n" +
				"& 'claude' 'p'\n",
		},
		{
			"no env",
			[]string{"claude", "p"},
			"& 'claude' 'p'\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			testenv.TempDir(t)
			script, _, _, _ := runWindowsOK(t, tc.argv)
			if want := "\ufeff" + tc.want; script != want {
				t.Fatalf("script text:\n got %q\nwant %q", script, want)
			}
		})
	}

	for _, argv := range [][]string{{"env"}, {"env", "TMPDIR=/tmp/scratch"}} {
		t.Run("env with no program "+strings.Join(argv, " "), func(t *testing.T) {
			testenv.TempDir(t)
			before := append([]string(nil), argv...)
			c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
			c.form = runFormWindows
			err := c.RunCommand(context.Background(), "p1", argv)
			if err == nil || !strings.Contains(err.Error(), "env") || !strings.Contains(err.Error(), "program") {
				t.Fatalf("err = %v, want an error that env has no program", err)
			}
			if len(f.calls) != 0 {
				t.Fatalf("runner called %d times, want 0: %v", len(f.calls), f.calls)
			}
			files, _ := filepath.Glob(filepath.Join(os.TempDir(), "anjir2-prompts", "run-*.ps1"))
			if len(files) != 0 {
				t.Fatalf("script files written: %v", files)
			}
			if !equalArgs(argv, before) {
				t.Fatalf("RunCommand changed the caller's argv: got %q, want %q", argv, before)
			}
		})
	}
}

func TestWindowsTypedLine(t *testing.T) {
	t.Run("exact line and file", func(t *testing.T) {
		dir := testenv.TempDir(t)
		script, path, line, _ := runWindowsOK(t, []string{"claude", "--model", "m1"})
		wantLine := typedLinePrefix + path + `"`
		if line != wantLine {
			t.Fatalf("typed line = %q, want %q", line, wantLine)
		}
		wantDir := filepath.Join(dir, "anjir2-prompts")
		if filepath.Dir(path) != wantDir {
			t.Fatalf("script dir = %q, want %q", filepath.Dir(path), wantDir)
		}
		if strings.Contains(filepath.Base(path), "claude") {
			t.Fatalf("script name %q holds an agent name", filepath.Base(path))
		}
		if want := "\ufeff& 'claude' '--model' 'm1'\n"; script != want {
			t.Fatalf("script text = %q, want %q", script, want)
		}
	})

	bad := []string{"$", "`", "%", `"`, "\u201c", "\u201d", "\u201e"}
	t.Run("refuses a path the shells read differently", func(t *testing.T) {
		if err := checkWindowsScriptPath(filepath.Join("C:\\tmp", "run-ok.ps1")); err != nil {
			t.Fatalf("plain path refused: %v", err)
		}
		for _, ch := range bad {
			path := filepath.Join("C:\\tmp", "run-"+ch+"-x.ps1")
			err := checkWindowsScriptPath(path)
			if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), ch) {
				t.Errorf("checkWindowsScriptPath(%q) = %v, want an error naming the path and %q", path, err, ch)
			}
		}
	})

	for _, ch := range []string{"$", "`", "%", `"`} {
		t.Run("TMPDIR holding "+ch, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "bad"+ch+"dir")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Skipf("cannot make a directory holding %q on this system: %v", ch, err)
			}
			t.Setenv("TMPDIR", dir)
			t.Setenv("TMP", dir)
			t.Setenv("TEMP", dir)
			c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
			c.form = runFormWindows
			err := c.RunCommand(context.Background(), "p1", []string{"claude"})
			if err == nil || !strings.Contains(err.Error(), ch) || !strings.Contains(err.Error(), dir) {
				t.Fatalf("err = %v, want an error naming the path with %q", err, ch)
			}
			if len(f.calls) != 0 {
				t.Fatalf("runner called %d times, want 0: %v", len(f.calls), f.calls)
			}
			files, _ := filepath.Glob(filepath.Join(dir, "anjir2-prompts", "run-*.ps1"))
			if len(files) != 0 {
				t.Fatalf("script files left behind: %v", files)
			}
		})
	}
}

func TestWindowsRunLimit(t *testing.T) {
	// The program "claude" and one argument of length n count as
	// 6+2 quotes + 1 space + 2 quotes + n = n+11 UTF-16 units.

	t.Run("just under the limit passes", func(t *testing.T) {
		testenv.TempDir(t)
		arg := strings.Repeat("a", 31988) // 31999 units
		c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
		c.form = runFormWindows
		if err := c.RunCommand(context.Background(), "p1", []string{"claude", arg}); err != nil {
			t.Fatalf("RunCommand at 31999 units: %v", err)
		}
		if len(f.calls) != 1 {
			t.Fatalf("runner called %d times, want 1", len(f.calls))
		}
		files, _ := filepath.Glob(filepath.Join(os.TempDir(), "anjir2-prompts", "run-*.ps1"))
		if len(files) != 1 {
			t.Fatalf("script files = %v, want one", files)
		}
	})

	t.Run("at the limit passes", func(t *testing.T) {
		testenv.TempDir(t)
		arg := strings.Repeat("a", 31989) // 32000 units
		c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
		c.form = runFormWindows
		if err := c.RunCommand(context.Background(), "p1", []string{"claude", arg}); err != nil {
			t.Fatalf("RunCommand at 32000 units: %v", err)
		}
		if len(f.calls) != 1 {
			t.Fatalf("runner called %d times, want 1", len(f.calls))
		}
	})

	t.Run("over the limit is refused before anything is written", func(t *testing.T) {
		testenv.TempDir(t)
		arg := strings.Repeat("a", 31990) // 32001 units
		c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
		c.form = runFormWindows
		err := c.RunCommand(context.Background(), "p1", []string{"claude", arg})
		if err == nil || !strings.Contains(err.Error(), "32001") || !strings.Contains(err.Error(), "32000") {
			t.Fatalf("err = %v, want an error naming the size and the limit", err)
		}
		if len(f.calls) != 0 {
			t.Fatalf("runner called %d times, want 0: %v", len(f.calls), f.calls)
		}
		files, _ := filepath.Glob(filepath.Join(os.TempDir(), "anjir2-prompts", "run-*.ps1"))
		if len(files) != 0 {
			t.Fatalf("script files written: %v", files)
		}
	})

	t.Run("umlaut counts one UTF-16 unit each", func(t *testing.T) {
		testenv.TempDir(t)
		arg := strings.Repeat("ü", 31989) // 32000 units, 63978 bytes
		c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
		c.form = runFormWindows
		if err := c.RunCommand(context.Background(), "p1", []string{"claude", arg}); err != nil {
			t.Fatalf("RunCommand at 32000 UTF-16 units: %v", err)
		}
		if len(f.calls) != 1 {
			t.Fatalf("runner called %d times, want 1", len(f.calls))
		}
	})

	t.Run("supplementary code point counts two UTF-16 units", func(t *testing.T) {
		testenv.TempDir(t)
		arg := strings.Repeat("😀", 15995) // 31990 UTF-16 units, 32001 total
		c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
		c.form = runFormWindows
		err := c.RunCommand(context.Background(), "p1", []string{"claude", arg})
		if err == nil || !strings.Contains(err.Error(), "32001") {
			t.Fatalf("err = %v, want the command over 32000 UTF-16 units", err)
		}
		if len(f.calls) != 0 {
			t.Fatalf("runner called %d times, want 0", len(f.calls))
		}
		files, _ := filepath.Glob(filepath.Join(os.TempDir(), "anjir2-prompts", "run-*.ps1"))
		if len(files) != 0 {
			t.Fatalf("script files written: %v", files)
		}
	})
}

func TestRunFormDefault(t *testing.T) {
	want := runFormPOSIX
	if runtime.GOOS == "windows" {
		want = runFormWindows
	}
	if got := New(nil).form; got != want {
		t.Fatalf("New form = %v, want %v on %s", got, want, runtime.GOOS)
	}
	c, _ := newFake(t)
	if c.form != runFormPOSIX {
		t.Fatalf("newFake form = %v, want the POSIX form", c.form)
	}
}
