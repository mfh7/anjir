package main

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// retryPrompt starts a new line offered after a blank one; EditLine redraws
// the prompt on every key, so the line end before it marks a new offer.
const retryPrompt = "\r\n\r\x1b[KA test command is needed. test_cmd: "

// TestPickTestCmd pins the returned command, the whole error and the number
// of lines offered again.
func TestPickTestCmd(t *testing.T) {
	const noCmd = "no test command given; nothing written: run anjir2 init again and enter the command that runs this repository's tests"
	for _, tc := range []struct {
		name, in, want, wantErr string
		retries                 int
	}{
		{"enter takes the detected", "\r", "go test ./...", "", 0},
		{"an edit changes it", "\x7f\x7f\x7fpkg/...\r", "go test ./pkg/...", "", 0},
		{"esc keeps the detected", "xx\x1b", "go test ./...", "", 0},
		{"end of input keeps the detected", "xx", "go test ./...", "", 0},
		{"blank, then a command", strings.Repeat("\x7f", 13) + "\rmake test\r", "make test", "", 1},
		{"three blanks", strings.Repeat("\x7f", 13) + "\r \r\r", "", noCmd, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			got, err := pickTestCmd("go test ./...", bufio.NewReader(strings.NewReader(tc.in)), &out, 80)
			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if got != tc.want || gotErr != tc.wantErr {
				t.Errorf("pickTestCmd = %q, %q; want %q, %q", got, gotErr, tc.want, tc.wantErr)
			}
			if !strings.HasPrefix(out.String(), "\r\x1b[Ktest_cmd: go test ./...") {
				t.Errorf("output %q does not start with the detected command", out.String())
			}
			if n := strings.Count(out.String(), retryPrompt); n != tc.retries {
				t.Errorf("retry prompt drawn %d times in %q, want %d", n, out.String(), tc.retries)
			}
		})
	}
}

// TestInitPickTestCmdOffer: the detected command is offered only on a
// terminal, with raw input, without project.toml and with a detected command;
// otherwise nothing is read and "" leaves the choice to init.
func TestInitPickTestCmdOffer(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		terminal, raw, file, goMod, want bool
	}{
		{"terminal, new, detected", true, true, false, true, true},
		{"pipe", false, true, false, true, false},
		{"no raw input", true, false, false, true, false},
		{"project.toml exists", true, true, true, true, false},
		{"nothing detected", true, true, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initDir(t)
			if tc.file {
				if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte("test_cmd = \"go test\"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tc.goMod {
				if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module x\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			old := initRawInput
			t.Cleanup(func() { initRawInput = old })
			restored := false
			initRawInput = func() (func(), bool) { return func() { restored = true }, tc.raw }
			in := bufio.NewReader(strings.NewReader("\rrest\n"))
			var out strings.Builder
			detected := ""
			if tc.goMod {
				detected = "go test ./..."
			}
			got, err := initPickTestCmd(repo, detected, in, &out, tc.terminal)
			if err != nil {
				t.Fatal(err)
			}
			want := ""
			if tc.want {
				want = "go test ./..."
			}
			if got != want {
				t.Errorf("initPickTestCmd = %q, want %q", got, want)
			}
			rest, _ := in.ReadString('\n')
			if offered := rest == "rest\n"; offered != tc.want {
				t.Errorf("line offered = %v (rest %q), want %v", offered, rest, tc.want)
			}
			if tc.want && !restored {
				t.Error("terminal not restored after the line")
			}
		})
	}
}

// TestInitPicksDetectedTestCmdOnTerminal: anjir2 init on a terminal, in a
// repository without project.toml, shows the detected command for editing and
// writes the edited one; three blank lines fail and write nothing.
func TestInitPicksDetectedTestCmdOnTerminal(t *testing.T) {
	for _, tc := range []struct{ name, in, wantErr, wantFile string }{
		{"edited", "\x7f\x7f\x7fpkg/...\r", "", "test_cmd = \"go test ./pkg/...\"\nworktrees_dir = \"\"\nbase_branch = \"\"\n"},
		{"three blanks", strings.Repeat("\x7f", 13) + "\r\r\r", errNoTestCmd.Error(), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateInitHome(t)
			fakeInitSeams(t, nil, true)
			old := initRawInput
			t.Cleanup(func() { initRawInput = old })
			initRawInput = func() (func(), bool) { return func() {}, true }
			repo := initRepo(t)
			if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module x\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Chdir(repo)
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.WriteString(tc.in); err != nil {
				t.Fatal(err)
			}
			w.Close()
			oldStdin := os.Stdin
			os.Stdin = r
			t.Cleanup(func() { os.Stdin = oldStdin })
			var runErr error
			out := captureStdout(t, func() { runErr = cmdInit(t.Context(), nil) })
			gotErr := ""
			if runErr != nil {
				gotErr = runErr.Error()
			}
			if gotErr != tc.wantErr {
				t.Fatalf("cmdInit error = %q, want %q", gotErr, tc.wantErr)
			}
			got, err := os.ReadFile(filepath.Join(repo, ".anjir2", "project.toml"))
			if tc.wantFile == "" {
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("project.toml = %q, %v; want none", got, err)
				}
				return
			}
			if err != nil || string(got) != tc.wantFile {
				t.Errorf("project.toml = %q, %v; want %q", got, err, tc.wantFile)
			}
			if !strings.Contains(out, "test_cmd: go test ./pkg/...\n") {
				t.Errorf("output lacks the edited test_cmd:\n%s", out)
			}
		})
	}
}
