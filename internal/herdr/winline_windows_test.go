//go:build windows

package herdr

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unicode/utf16"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// roundTripRecord is what the test binary writes when the leading env of the
// script starts it: its arguments and the temp variables Windows programs read.
type roundTripRecord struct {
	Args   []string `json:"args"`
	TMPDIR string   `json:"tmpdir"`
	TMP    string   `json:"tmp"`
	TEMP   string   `json:"temp"`
}

// init lets the test binary stand in for the launched program. The leading
// env of the script sets ANJIR2_WINROUNDTRIP_OUT; with it the binary records
// its arguments and temp variables and exits, before the tests run.
func init() {
	out := os.Getenv("ANJIR2_WINROUNDTRIP_OUT")
	if out == "" {
		return
	}
	rec := roundTripRecord{
		Args:   os.Args[1:],
		TMPDIR: os.Getenv("TMPDIR"),
		TMP:    os.Getenv("TMP"),
		TEMP:   os.Getenv("TEMP"),
	}
	data, err := json.Marshal(rec)
	if err != nil {
		fmt.Fprintln(os.Stderr, "win round trip: marshal:", err)
		os.Exit(2)
	}
	if err := os.WriteFile(out, data, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "win round trip: write:", err)
		os.Exit(2)
	}
	os.Exit(0)
}

// encodedPowerShellCommand returns s as the base64 UTF-16LE text that
// powershell.exe and pwsh take with -EncodedCommand.
func encodedPowerShellCommand(s string) string {
	units := utf16.Encode([]rune(s))
	b := make([]byte, 2*len(units))
	for i, u := range units {
		b[2*i] = byte(u)
		b[2*i+1] = byte(u >> 8)
	}
	return base64.StdEncoding.EncodeToString(b)
}

// runTypedLine runs the typed launcher line through one outer shell, as a
// pane of that shell does.
func runTypedLine(t *testing.T, shell, typedLine string) (string, error) {
	t.Helper()
	switch shell {
	case "powershell.exe", "pwsh":
		path, err := exec.LookPath(shell)
		if err != nil {
			t.Fatalf("LookPath %s: %v", shell, err)
		}
		cmd := exec.Command(path, "-NoLogo", "-NoProfile", "-EncodedCommand", encodedPowerShellCommand(typedLine))
		out, err := cmd.CombinedOutput()
		return string(out), err
	case "cmd":
		path, err := exec.LookPath("cmd.exe")
		if err != nil {
			t.Fatalf("LookPath cmd.exe: %v", err)
		}
		cmd := exec.Command(path)
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /c ` + typedLine}
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	t.Fatalf("unknown shell %q", shell)
	return "", nil
}

func windowsOuterShells(t *testing.T) []string {
	t.Helper()
	if _, err := exec.LookPath("powershell.exe"); err != nil {
		t.Skipf("powershell.exe not on PATH: %v", err)
	}
	shells := []string{"powershell.exe", "cmd"}
	if _, err := exec.LookPath("pwsh"); err == nil {
		shells = append(shells, "pwsh")
	}
	return shells
}

func TestWindowsRoundTrip(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	shells := windowsOuterShells(t)

	npmDir := t.TempDir()
	ps1 := filepath.Join(npmDir, "tool.ps1")
	// Like an npm-installed pi.ps1: forward $args to the real program. npm
	// also installs a .cmd beside it, which PowerShell must not prefer.
	script := "& '" + strings.ReplaceAll(exe, "'", "''") + "' @args\nexit $LASTEXITCODE\n"
	if err := os.WriteFile(ps1, []byte(script), 0o644); err != nil {
		t.Fatalf("write %s: %v", ps1, err)
	}
	cmd := filepath.Join(npmDir, "tool.cmd")
	if err := os.WriteFile(cmd, []byte("@echo off\r\nexit /b 99\r\n"), 0o644); err != nil {
		t.Fatalf("write %s: %v", cmd, err)
	}

	for _, shell := range shells {
		for _, form := range []string{"direct", "npm-ps1"} {
			t.Run(shell+"/"+form, func(t *testing.T) {
				testenv.TempDir(t)
				scratch := t.TempDir()
				out := filepath.Join(t.TempDir(), "record.json")
				argv := []string{"env", "TMPDIR=" + scratch, "ANJIR2_WINROUNDTRIP_OUT=" + out}
				program := exe
				if form == "npm-ps1" {
					program = "tool"
					argv = append(argv, "PATH="+npmDir+string(os.PathListSeparator)+os.Getenv("PATH"))
				}
				argv = append(argv, program)
				args := hostileWindowsArgs()
				argv = append(argv, args...)

				c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
				c.form = runFormWindows
				if err := c.RunCommand(context.Background(), "p1", argv); err != nil {
					t.Fatalf("RunCommand: %v", err)
				}
				if len(f.calls) != 1 || len(f.calls[0]) != 4 {
					t.Fatalf("calls = %v, want one pane run", f.calls)
				}
				typed := f.calls[0][3]
				output, runErr := runTypedLine(t, shell, typed)
				if runErr != nil {
					t.Fatalf("%s failed: %v\noutput: %s", shell, runErr, output)
				}
				data, err := os.ReadFile(out)
				if err != nil {
					t.Fatalf("program did not run (read %s: %v)\noutput: %s", out, err, output)
				}
				var rec roundTripRecord
				if err := json.Unmarshal(data, &rec); err != nil {
					t.Fatalf("record: %v (%s)", err, data)
				}
				if !equalArgs(rec.Args, args) {
					t.Fatalf("args = %q, want %q", rec.Args, args)
				}
				for _, got := range []struct {
					name, value string
				}{
					{"TMPDIR", rec.TMPDIR},
					{"TMP", rec.TMP},
					{"TEMP", rec.TEMP},
				} {
					if got.value != scratch {
						t.Errorf("%s = %q, want %q", got.name, got.value, scratch)
					}
				}
			})
		}
	}
}

func TestWindowsCmdRefused(t *testing.T) {
	shells := windowsOuterShells(t)
	for _, arg := range []string{"line1\nline2", `say "a b"`} {
		t.Run(fmt.Sprintf("%q", arg), func(t *testing.T) {
			testenv.TempDir(t)
			dir := t.TempDir()
			marker := filepath.Join(dir, "ran.txt")
			prog := filepath.Join(dir, "tool.cmd")
			body := "@echo off\r\n> \"" + marker + "\" echo ran\r\nexit /b 0\r\n"
			if err := os.WriteFile(prog, []byte(body), 0o644); err != nil {
				t.Fatalf("write %s: %v", prog, err)
			}
			c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
			c.form = runFormWindows
			if err := c.RunCommand(context.Background(), "p1", []string{prog, arg}); err != nil {
				t.Fatalf("RunCommand: %v", err)
			}
			typed := f.calls[0][3]
			for _, shell := range shells {
				output, err := runTypedLine(t, shell, typed)
				if !strings.Contains(output, windowsCmdRefusedMessage) {
					t.Errorf("%s output = %q (err %v), want the refusal line %q", shell, output, err, windowsCmdRefusedMessage)
				}
				if _, statErr := os.Stat(marker); !os.IsNotExist(statErr) {
					t.Fatalf("%s ran the .cmd program (marker stat error %v); output %q", shell, statErr, output)
				}
			}
		})
	}
}
