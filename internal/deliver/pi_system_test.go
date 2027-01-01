package deliver

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/cmdline"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// piTestPipeHex is 32 lower-case hex digits.
const piTestPipeHex = "0123456789abcdef0123456789abcdef"

func piTestPipeLine(hexDigits string) string {
	return piPipeNamePrefix + hexDigits + "\n"
}

// TestPiPipeAddress pins rule 1: the exact 52-byte address line is accepted,
// every other content is refused, and only a missing file keeps fs.ErrNotExist.
func TestPiPipeAddress(t *testing.T) {
	validLine := piTestPipeLine(piTestPipeHex)
	if len(validLine) != 52 {
		t.Fatalf("the valid address line is %d bytes, want 52", len(validLine))
	}
	validName := piPipeNamePrefix + piTestPipeHex

	t.Run("exact line accepted", func(t *testing.T) {
		got, err := piPipeAddressData([]byte(validLine))
		if err != nil || got != validName {
			t.Fatalf("piPipeAddressData = %q, %v; want %q", got, err, validName)
		}
	})

	refusals := []struct {
		name string
		data []byte
	}{
		{"31 hex digits", []byte(piTestPipeLine(piTestPipeHex[:31]))},
		{"33 hex digits", []byte(piTestPipeLine(piTestPipeHex + "a"))},
		{"no newline", []byte(validName)},
		{"52 bytes without a newline", []byte(piTestPipeLine(piTestPipeHex)[:51] + "x")},
		{"CRLF", []byte(piPipeNamePrefix + piTestPipeHex + "\r\n")},
		{"31 hex digits and CRLF", []byte(piPipeNamePrefix + piTestPipeHex[:31] + "\r\n")},
		{"BOM", []byte("\ufeff" + validLine)},
		{"BOM cut to 52 bytes", []byte(("\ufeff" + validLine)[:52])},
		{"upper-case hex", []byte(piTestPipeLine(strings.ToUpper(piTestPipeHex)))},
		{"mixed-case hex", []byte(piTestPipeLine("0123456789ABCDEF" + piTestPipeHex[16:]))},
		{"another pipe", []byte(`\\.\pipe\other-` + piTestPipeHex + "\n")},
		{"another pipe prefix", []byte(`\\.\pipe\anjir2-px-` + piTestPipeHex + "\n")},
		{"another machine", []byte(`\\host\pipe\anjir2-pi-` + piTestPipeHex + "\n")},
		{"a path", []byte(`C:\n\p-0123456789abcdef.pipe` + "\n")},
		{"empty", []byte{}},
		{"newline only", []byte("\n")},
		{"one extra byte", []byte(validLine + "x")},
		{"over the read limit", []byte(validLine + strings.Repeat("x", 100))},
	}
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := piPipeAddressData(tc.data); err == nil {
				t.Fatalf("piPipeAddressData accepted %q", got)
			}
			if errors.Is(piPipeAddressErr(tc.data), fs.ErrNotExist) {
				t.Error("a content refusal must not match fs.ErrNotExist")
			}
		})
	}

	dir := t.TempDir()
	writeFile := func(t *testing.T, name, content string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return path
	}

	t.Run("file with exact line accepted", func(t *testing.T) {
		path := writeFile(t, "valid.pipe", validLine)
		got, err := readPiPipeAddress(path)
		if err != nil || got != validName {
			t.Fatalf("readPiPipeAddress = %q, %v; want %q", got, err, validName)
		}
	})

	t.Run("missing file keeps ErrNotExist and the missing cause", func(t *testing.T) {
		_, err := readPiPipeAddress(filepath.Join(dir, "missing.pipe"))
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("error = %v, want fs.ErrNotExist", err)
		}
		if piBindingCause(err) != piBindingMissing {
			t.Errorf("piBindingCause = %v, want piBindingMissing", piBindingCause(err))
		}
	})

	t.Run("empty file is not missing", func(t *testing.T) {
		path := writeFile(t, "empty.pipe", "")
		_, err := readPiPipeAddress(path)
		if err == nil {
			t.Fatal("an empty address file was accepted")
		}
		if errors.Is(err, fs.ErrNotExist) {
			t.Errorf("empty file error = %v, want no fs.ErrNotExist", err)
		}
		if piBindingCause(err) != piBindingOther {
			t.Errorf("piBindingCause = %v, want piBindingOther (no cure)", piBindingCause(err))
		}
	})

	t.Run("oversized file refused after 53 bytes", func(t *testing.T) {
		path := writeFile(t, "long.pipe", validLine+strings.Repeat("x", 100))
		_, err := readPiPipeAddress(path)
		if err == nil {
			t.Fatal("an oversized address file was accepted")
		}
		if errors.Is(err, fs.ErrNotExist) {
			t.Errorf("oversized file error = %v, want no fs.ErrNotExist", err)
		}
	})

	t.Run("cut line of 51 bytes refused", func(t *testing.T) {
		path := writeFile(t, "cut.pipe", piTestPipeLine(piTestPipeHex[:31]))
		if _, err := readPiPipeAddress(path); err == nil {
			t.Fatal("a 51-byte address file was accepted")
		}
	})

	t.Run("31 and 33 hex files refused", func(t *testing.T) {
		for _, name := range []string{"hex31.pipe", "hex33.pipe"} {
			content := piTestPipeLine(piTestPipeHex[:31])
			if name == "hex33.pipe" {
				content = piTestPipeLine(piTestPipeHex + "a")
			}
			path := writeFile(t, name, content)
			if _, err := readPiPipeAddress(path); err == nil || errors.Is(err, fs.ErrNotExist) {
				t.Errorf("readPiPipeAddress(%s) = %v, want a non-missing refusal", name, err)
			}
		}
	})

	t.Run("directory refused", func(t *testing.T) {
		path := filepath.Join(dir, "address-dir.pipe")
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		_, err := readPiPipeAddress(path)
		if err == nil {
			t.Fatal("a directory was accepted as an address file")
		}
		if errors.Is(err, fs.ErrNotExist) {
			t.Errorf("directory error = %v, want no fs.ErrNotExist", err)
		}
	})

	t.Run("symlink refused", func(t *testing.T) {
		target := writeFile(t, "target.pipe", validLine)
		link := filepath.Join(dir, "link.pipe")
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("a symlink cannot be made here: %v", err)
		}
		_, err := readPiPipeAddress(link)
		if err == nil {
			t.Fatal("a symlink was accepted as an address file")
		}
		if errors.Is(err, fs.ErrNotExist) {
			t.Errorf("symlink error = %v, want no fs.ErrNotExist", err)
		}
	})

	t.Run("unreadable file is not missing", func(t *testing.T) {
		path := writeFile(t, "unreadable.pipe", validLine)
		if err := os.Chmod(path, 0); err != nil {
			t.Skipf("chmod: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
		f, err := os.Open(path)
		if err == nil {
			_ = f.Close()
			t.Skip("file permissions are not enforced here")
		}
		_, err = readPiPipeAddress(path)
		if err == nil {
			t.Fatal("an unreadable address file was accepted")
		}
		if errors.Is(err, fs.ErrNotExist) {
			t.Errorf("unreadable file error = %v, want no fs.ErrNotExist", err)
		}
	})
}

// piPipeAddressErr returns the pure line error for data, so a test can check
// that no refusal of a content rule matches fs.ErrNotExist.
func piPipeAddressErr(data []byte) error {
	_, err := piPipeAddressData(data)
	return err
}

// TestPiWindowsDir pins the Windows folder contract: absolute, strictly below
// the home folder on the cleaned path text with either slash and any case,
// every part a real directory, and links or junctions refused at any depth.
func TestPiWindowsDir(t *testing.T) {
	t.Run("lexical path rule", func(t *testing.T) {
		cases := []struct {
			name  string
			home  string
			dir   string
			parts []string
			why   string
		}{
			{
				name:  "plain below home",
				home:  `C:\Users\a`,
				dir:   `C:\Users\a\.anjir2\pi`,
				parts: []string{`C:\Users\a\.anjir2`, `C:\Users\a\.anjir2\pi`},
			},
			{
				name:  "either slash and any case",
				home:  `C:\Users\A`,
				dir:   `c:/users/a/.anjir2/pi`,
				parts: []string{`c:\users\a\.anjir2`, `c:\users\a\.anjir2\pi`},
			},
			{
				name:  "dot and dotdot resolved lexically",
				home:  `C:\Users\a`,
				dir:   `C:\Users\a\.anjir2\x\..\pi\.`,
				parts: []string{`C:\Users\a\.anjir2`, `C:\Users\a\.anjir2\pi`},
			},
			{
				name:  "dotdot through home stays below",
				home:  `C:\Users\a`,
				dir:   `C:\Users\a\x\..\.anjir2\pi`,
				parts: []string{`C:\Users\a\.anjir2`, `C:\Users\a\.anjir2\pi`},
			},
			{
				name:  "a name starting with dotdot is a normal name",
				home:  `C:\Users\a`,
				dir:   `C:\Users\a\..x\pi`,
				parts: []string{`C:\Users\a\..x`, `C:\Users\a\..x\pi`},
			},
			{
				name:  "UNC below home",
				home:  `\\server\share\Users\a`,
				dir:   `//SERVER/share/users/a/.anjir2/pi`,
				parts: []string{`\\SERVER\share\users\a\.anjir2`, `\\SERVER\share\users\a\.anjir2\pi`},
			},
			{
				name: "drive without a slash is not absolute",
				home: `C:\Users\a`,
				dir:  `C:pi`,
				why:  "not absolute",
			},
			{
				name: "rooted path without a drive is not absolute",
				home: `C:\Users\a`,
				dir:  `\pi`,
				why:  "not absolute",
			},
			{
				name: "relative path is not absolute",
				home: `C:\Users\a`,
				dir:  `pi\dir`,
				why:  "not absolute",
			},
			{
				name: "the home folder itself is refused",
				home: `C:\Users\a`,
				dir:  `C:\Users\a`,
				why:  "not below the home folder",
			},
			{
				name: "dotdot resolving to home is refused",
				home: `C:\Users\a`,
				dir:  `C:\Users\a\x\..`,
				why:  "not below the home folder",
			},
			{
				name: "a sibling sharing the home prefix is refused",
				home: `C:\Users\a`,
				dir:  `C:\Users\ab\.anjir2\pi`,
				why:  "not below the home folder",
			},
			{
				name: "a folder outside home is refused with the reason",
				home: `C:\Users\a`,
				dir:  `C:\Users\b\.anjir2\pi`,
				why:  "not below the home folder",
			},
			{
				name: "another drive is refused",
				home: `C:\Users\a`,
				dir:  `D:\Users\a\.anjir2\pi`,
				why:  "not below the home folder",
			},
			{
				name: "dotdot escaping home is refused",
				home: `C:\Users\a`,
				dir:  `C:\Users\a\..\b\.anjir2\pi`,
				why:  "not below the home folder",
			},
			{
				name: "a UNC sibling share is refused",
				home: `\\server\share\Users\a`,
				dir:  `\\server\other\Users\a\.anjir2\pi`,
				why:  "not below the home folder",
			},
			{
				name: "a drive-relative home folder is refused",
				home: `home`,
				dir:  `C:\home\.anjir2\pi`,
				why:  "not below the home folder",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				parts, err := piWindowsDirParts(tc.dir, tc.home)
				if tc.why != "" {
					if err == nil {
						t.Fatalf("piWindowsDirParts accepted %q", tc.dir)
					}
					if !strings.Contains(err.Error(), tc.why) {
						t.Errorf("error = %q, want it to contain %q", err, tc.why)
					}
					return
				}
				if err != nil {
					t.Fatalf("piWindowsDirParts: %v", err)
				}
				if len(parts) != len(tc.parts) {
					t.Fatalf("parts = %q, want %q", parts, tc.parts)
				}
				for i := range parts {
					if parts[i] != tc.parts[i] {
						t.Errorf("part %d = %q, want %q", i, parts[i], tc.parts[i])
					}
				}
			})
		}
	})

	t.Run("Lstat facts rule", func(t *testing.T) {
		const home = `C:\Users\a`
		const dir = `C:\Users\a\.anjir2\pi`
		parts, err := piWindowsDirParts(dir, home)
		if err != nil {
			t.Fatalf("piWindowsDirParts: %v", err)
		}
		if len(parts) != 2 {
			t.Fatalf("parts = %q, want 2", parts)
		}
		realDir := piPathFacts{IsDir: true, Mode: fs.ModeDir | 0o755}
		if err := piWindowsDirRule(parts, []piPathFacts{realDir, realDir}); err != nil {
			t.Fatalf("two real directories refused: %v", err)
		}
		notDir := piPathFacts{Mode: 0o644}
		if err := piWindowsDirRule(parts, []piPathFacts{realDir, notDir}); err == nil || !strings.Contains(err.Error(), "not a directory") {
			t.Errorf("error = %v, want a not-directory refusal", err)
		}
		for _, tc := range []struct {
			name  string
			facts []piPathFacts
		}{
			{"symlink on the folder", []piPathFacts{realDir, {Mode: fs.ModeSymlink | 0o777}}},
			{"junction on the folder", []piPathFacts{realDir, {Mode: fs.ModeIrregular}}},
			{"symlink in the middle", []piPathFacts{{Mode: fs.ModeSymlink | 0o777}, realDir}},
			{"junction in the middle", []piPathFacts{{Mode: fs.ModeIrregular}, realDir}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				err := piWindowsDirRule(parts, tc.facts)
				if err == nil {
					t.Fatalf("piWindowsDirRule accepted %s", tc.name)
				}
				if !strings.Contains(err.Error(), "link or junction") {
					t.Errorf("error = %q, want a link or junction refusal", err)
				}
			})
		}
		t.Run("missing middle part keeps ErrNotExist and the cure rule", func(t *testing.T) {
			err := piWindowsDirRule(parts, []piPathFacts{{Err: fs.ErrNotExist}, realDir})
			if !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("error = %v, want fs.ErrNotExist", err)
			}
			if got := piDirCause(err, false); got != piBindingMissing {
				t.Errorf("default folder cause = %v, want piBindingMissing (cure)", got)
			}
			if got := piDirCause(err, true); got != piBindingOther {
				t.Errorf("env folder cause = %v, want piBindingOther (no cure)", got)
			}
		})
		t.Run("missing folder keeps ErrNotExist and the cure rule", func(t *testing.T) {
			err := piWindowsDirRule(parts, []piPathFacts{realDir, {Err: fs.ErrNotExist}})
			if !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("error = %v, want fs.ErrNotExist", err)
			}
			if got := piDirCause(err, false); got != piBindingMissing {
				t.Errorf("default folder cause = %v, want piBindingMissing (cure)", got)
			}
			if got := piDirCause(err, true); got != piBindingOther {
				t.Errorf("env folder cause = %v, want piBindingOther (no cure)", got)
			}
		})
		t.Run("unreadable middle part is not missing", func(t *testing.T) {
			err := piWindowsDirRule(parts, []piPathFacts{{Err: fs.ErrPermission}, realDir})
			if err == nil {
				t.Fatal("an unreadable part was accepted")
			}
			if errors.Is(err, fs.ErrNotExist) || piDirCause(err, false) == piBindingMissing {
				t.Errorf("error = %v, want no missing cause", err)
			}
		})
		t.Run("fact count must match the parts", func(t *testing.T) {
			if err := piWindowsDirRule(parts, []piPathFacts{realDir}); err == nil {
				t.Fatal("a mismatched fact list was accepted")
			}
		})
	})
}

// TestPiWindowsProcesses pins the contract's command-line table row for row,
// the raw-line cmd reading on a line cmdline.Words cannot split, and the
// process list rules on Windows against the unchanged unix rules.
func TestPiWindowsProcesses(t *testing.T) {
	table := []struct {
		line string
		want bool
	}{
		{`node.exe "C:\Users\a b\npm\node_modules\@x\pi-coding-agent\dist\cli.js"`, true},
		{`node.exe C:/n/PI-CODING-AGENT/dist/bundle/CLI.js --model m`, true},
		{`pi`, true},
		{`C:\n\pi.cmd --model m`, true},
		{`cmd.exe /d /s /c pi`, true},
		{`C:\WINDOWS\system32\cmd.exe /c ""C:\n\pi.cmd""`, true},
		{`"C:\WINDOWS\system32\cmd.exe" /c pi.cmd`, true},
		{`C:\WINDOWS\system32\cmd.exe /c ""C:\a b\pi.cmd" --model "x y""`, true},
		{`cmd.exe /c "C:\a b\pi.cmd" --model m`, true},
		{`C:\Windows\System32\cmd.exe /k C:\n\pi.cmd`, true},
		{`powershell.exe -NoProfile -File C:\n\pi.ps1`, true},
		{`pwsh -Command pi`, true},
		{`node.exe other.js pi`, false},
		{`node.exe other.js pi.cmd`, false},
		{`node.exe /c pi`, false},
		{`cmd.exe -file pi`, false},
		{`cmd.exe /c echo pi`, false},
		{`cmd.exe /c ""C:\a b\other.cmd" pi.cmd"`, false},
		{`cmd.exe /c "C:\a b\pi.cmd`, false},
		{`cmd.exe pi /c pi`, false},
		{`cmd.exe /c`, false},
		{`pi "x""y"`, false},
		{`pi "abc`, false},
		{`"C:\n\pi.cmd"junk.exe a`, false},
		{`node.exe C:\n\@oh-my-pi\pi-coding-agent\dist\cli.js`, false},
		{`node.exe C:\n\mypi-coding-agent\dist\cli.js`, false},
		{`node.exe C:\n\pi-coding-agent\dist\cli.js.bak`, false},
		{`pip.exe`, false},
		{``, false},
	}
	for _, row := range table {
		t.Run(row.line, func(t *testing.T) {
			procs := []herdr.ForegroundProc{{PID: 7, Name: "node", Argv0: "node", Cmdline: row.line}}
			got := len(piProcessesFor(piSystemWindows, procs)) == 1
			if got != row.want {
				t.Errorf("Windows processes for %q = %v, want %v", row.line, got, row.want)
			}
		})
	}

	t.Run("failed split still reads the cmd program from the raw line", func(t *testing.T) {
		const line = `cmd.exe /c ""C:\n\pi.cmd" "x""y"`
		if _, err := cmdline.Words(cmdline.Windows, line); err == nil {
			t.Fatalf("cmdline.Words split %q, want a failed split", line)
		}
		procs := []herdr.ForegroundProc{{PID: 7, Name: "node", Argv0: "node", Cmdline: line}}
		if len(piProcessesFor(piSystemWindows, procs)) != 1 {
			t.Errorf("Windows processes did not name Pi for the failed-split cmd line %q", line)
		}
	})

	t.Run("zero, one and two processes", func(t *testing.T) {
		if got := piProcessesFor(piSystemWindows, nil); len(got) != 0 {
			t.Errorf("zero processes = %v, want none", got)
		}
		if got := piProcessesFor(piSystemWindows, []herdr.ForegroundProc{}); len(got) != 0 {
			t.Errorf("empty process list = %v, want none", got)
		}
		one := []herdr.ForegroundProc{{PID: 7, Name: "pi"}}
		if got := piProcessesFor(piSystemWindows, one); len(got) != 1 {
			t.Errorf("one pi process = %v, want it", got)
		}
		twoPi := []herdr.ForegroundProc{{PID: 7, Name: "pi"}, {PID: 8, Argv0: `C:\n\pi.cmd`}}
		if got := piProcessesFor(piSystemWindows, twoPi); len(got) != 0 {
			t.Errorf("two pi processes = %v, want a refusal", got)
		}
		onePiOneOther := []herdr.ForegroundProc{{PID: 7, Name: "pi"}, {PID: 8, Name: "node", Argv0: "node"}}
		if got := piProcessesFor(piSystemWindows, onePiOneOther); len(got) != 0 {
			t.Errorf("one pi and one other process = %v, want a refusal, the contract wants one process", got)
		}
	})

	t.Run("named by name or argv0 only", func(t *testing.T) {
		for _, p := range []herdr.ForegroundProc{
			{PID: 7, Name: "pi"},
			{PID: 7, Name: "PI.EXE"},
			{PID: 7, Name: "pi.cmd"},
			{PID: 7, Argv0: `C:\n\pi.cmd`},
			{PID: 7, Argv0: `C:/n/PI.PS1`},
			{PID: 7, Argv0: `C:\n\pi-coding-agent\dist\cli.js`},
			{PID: 7, Argv0: "pi"},
		} {
			if got := piProcessesFor(piSystemWindows, []herdr.ForegroundProc{p}); len(got) != 1 {
				t.Errorf("process %+v = %v, want it named Pi", p, got)
			}
		}
	})

	t.Run("pi.bat is not one of the four pi programs", func(t *testing.T) {
		for _, p := range []herdr.ForegroundProc{
			{PID: 7, Name: "pi.bat"},
			{PID: 7, Argv0: `C:\n\pi.bat`},
			{PID: 7, Name: "node", Argv0: "node", Cmdline: `C:\n\pi.bat --model m`},
		} {
			if got := piProcessesFor(piSystemWindows, []herdr.ForegroundProc{p}); len(got) != 0 {
				t.Errorf("process %+v = %v, want no pi", p, got)
			}
		}
	})

	t.Run("unix rules unchanged for a unix system value", func(t *testing.T) {
		cases := []struct {
			name  string
			procs []herdr.ForegroundProc
			want  int
		}{
			{"named pi", []herdr.ForegroundProc{{PID: 7, Name: "pi"}}, 1},
			{"argv0 base pi", []herdr.ForegroundProc{{PID: 7, Name: "node", Argv0: "/usr/local/bin/pi"}}, 1},
			{"argv0 bare pi", []herdr.ForegroundProc{{PID: 7, Name: "node", Argv0: "pi"}}, 1},
			{"cmdline mention only", []herdr.ForegroundProc{{PID: 7, Name: "node", Argv0: "node", Cmdline: "node pi --session x"}}, 0},
			{"cli.js on unix is not a process rule", []herdr.ForegroundProc{{PID: 7, Name: "node", Argv0: "node", Cmdline: "node /x/pi-coding-agent/dist/cli.js"}}, 0},
			{"pi.exe is not unix pi", []herdr.ForegroundProc{{PID: 7, Name: "node", Argv0: "pi.exe"}}, 0},
			{"backslash path is not a unix base name on any host", []herdr.ForegroundProc{{PID: 7, Name: "node", Argv0: `C:\n\pi`}}, 0},
			{"two pi processes are both returned on unix", []herdr.ForegroundProc{{PID: 7, Name: "pi"}, {PID: 8, Argv0: "/usr/bin/pi"}}, 2},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if got := piProcessesFor(piSystemUnix, tc.procs); len(got) != tc.want {
					t.Errorf("piProcessesFor(unix) = %v, want %d matches", got, tc.want)
				}
			})
		}
	})
}

// TestPiWindowsEndpoint pins the .pipe ending, the golden hash and the absent
// length limit on Windows.
func TestPiWindowsEndpoint(t *testing.T) {
	const terminal = "term_66011ee2cf8391f4"
	const session = "/tmp/anjir2-pi/session.jsonl"

	got, err := piEndpointFor(piSystemWindows, `C:\Users\a\.anjir2\pi`, terminal, session)
	if err != nil {
		t.Fatalf("piEndpointFor: %v", err)
	}
	want := `C:\Users\a\.anjir2\pi\p-f74c3106470acd90.pipe`
	if got != want {
		t.Fatalf("piEndpointFor = %q, want %q", got, want)
	}
	if again, err := piEndpointFor(piSystemWindows, `C:\Users\a\.anjir2\pi\`, terminal, session); err != nil || again != want {
		t.Fatalf("piEndpointFor with a trailing slash = %q, %v; want %q", again, err, want)
	}

	// No length limit: the unix over-100-byte refusal does not apply here.
	for _, tc := range []struct {
		name string
		dir  string
	}{
		{"exactly 100 bytes", `C:\Users\a\.anjir2\` + strings.Repeat("d", 57)},
		{"101 bytes", `C:\Users\a\.anjir2\` + strings.Repeat("d", 58)},
		{"a long folder", `C:\Users\a\.anjir2\` + strings.Repeat("d", 300)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			endpoint, err := piEndpointFor(piSystemWindows, tc.dir, terminal, session)
			if err != nil {
				t.Fatalf("piEndpointFor refused a long Windows folder: %v", err)
			}
			if !strings.HasSuffix(endpoint, `\p-f74c3106470acd90.pipe`) {
				t.Errorf("endpoint = %q, want the .pipe name for the golden hash", endpoint)
			}
			if !strings.HasSuffix(endpoint, ".pipe") || strings.HasSuffix(endpoint, ".sock") {
				t.Errorf("endpoint = %q, want the .pipe ending only", endpoint)
			}
		})
	}

	t.Run("long terminal and session keep the hash formula", func(t *testing.T) {
		longTerminal := strings.Repeat("t", 200)
		longSession := `C:\` + strings.Repeat("s", 300) + `\session.jsonl`
		endpoint, err := piEndpointFor(piSystemWindows, `C:\Users\a\.anjir2\pi`, longTerminal, longSession)
		if err != nil {
			t.Fatalf("piEndpointFor: %v", err)
		}
		if !strings.HasPrefix(endpoint, `C:\Users\a\.anjir2\pi\p-`) || !strings.HasSuffix(endpoint, ".pipe") {
			t.Errorf("endpoint = %q, want p-<hash>.pipe in the folder", endpoint)
		}
		name := endpoint[strings.LastIndex(endpoint, `\`)+1:]
		if len(name) != len("p-")+16+len(".pipe") {
			t.Errorf("endpoint base = %q, want p-<16 hex>.pipe", name)
		}
	})
}
