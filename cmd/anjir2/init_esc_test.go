package main

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestEditTestCmdBlankCancels: on a blank test_cmd, Esc, Ctrl-C or the end of
// input cancel with config.InitCancelled and write nothing, also after a
// blank line; on a test_cmd with a command they keep it (TestEditTestCmd).
// Ctrl-D is a control character the raw line ignores, not the end of input.
func TestEditTestCmdBlankCancels(t *testing.T) {
	const file = "test_cmd = \"\"\nbase_branch = \"\"\n"
	for _, tc := range []struct{ name, in string }{
		{"esc", "\x1b"},
		{"ctrl-c", "ma\x03"},
		{"end of input", "make"},
		{"esc after a blank line", "\r\x1b"},
		{"ctrl-d ignored, then esc", "\x04\x1b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initDir(t)
			path := filepath.Join(repo, ".anjir2", "project.toml")
			if err := os.WriteFile(path, []byte(file), 0o644); err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			err := editTestCmd(repo, bufio.NewReader(strings.NewReader(tc.in)), &out, 80)
			if want := config.InitCancelled(path).Error(); err == nil || err.Error() != want {
				t.Errorf("editTestCmd error = %v, want %q", err, want)
			}
			if got, _ := os.ReadFile(path); string(got) != file {
				t.Errorf("file = %q, want %q", got, file)
			}
		})
	}
}

// TestEditTestCmdCtrlDIgnored: Ctrl-D on the raw edit line adds nothing and
// ends nothing; the line typed after it is saved.
func TestEditTestCmdCtrlDIgnored(t *testing.T) {
	repo := initDir(t)
	path := filepath.Join(repo, ".anjir2", "project.toml")
	if err := os.WriteFile(path, []byte("test_cmd = \"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := editTestCmd(repo, bufio.NewReader(strings.NewReader("\x04make\x04 test\r")), &out, 80); err != nil {
		t.Fatalf("editTestCmd: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "test_cmd = \"make test\"\n" {
		t.Errorf("file = %q, want test_cmd = \"make test\"", got)
	}
}

// fileState is a path's existence and bytes, for a before and after compare.
type fileState struct {
	exists bool
	data   string
}

func stateOf(t *testing.T, path string) fileState {
	t.Helper()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fileState{}
	}
	if err != nil {
		t.Fatal(err)
	}
	return fileState{true, string(data)}
}

// TestInitBlankTestCmdEnds: anjir2 init on a project.toml with a blank
// test_cmd reads the command from a stdin that is not a terminal and goes on;
// Esc on a terminal's edit line, or an escape byte in the answer to a new
// file's question, stops init with the cancel line before anything is
// written: project.toml, .anjir2 and the exclude file keep their existence
// and bytes, and nothing is printed on stdout.
func TestInitBlankTestCmdEnds(t *testing.T) {
	const blank = "test_cmd = \"\"\nworktrees_dir = \"\"\nbase_branch = \"\"\n"
	for _, tc := range []struct {
		name, file, in string
		terminal       bool
		wantCmd        string
	}{
		{"pipe reads the command", blank, "make test\n", false, "make test"},
		{"esc on a terminal cancels", blank, "\x1b", true, ""},
		{"esc at a new file's question cancels", "", "\x1b\n", false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateInitHome(t)
			fakeInitSeams(t, nil, tc.terminal)
			old := initRawInput
			t.Cleanup(func() { initRawInput = old })
			initRawInput = func() (func(), bool) { return func() {}, true }
			repo, err := filepath.EvalSymlinks(initRepo(t))
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(repo, ".anjir2", "project.toml")
			if tc.file != "" {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tc.file), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			exclude := filepath.Join(repo, ".git", "info", "exclude")
			beforeFile, beforeExclude := stateOf(t, path), stateOf(t, exclude)
			_, dirErr := os.Stat(filepath.Dir(path))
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
			if tc.wantCmd == "" {
				if want := config.InitCancelled(path).Error(); runErr == nil || runErr.Error() != want {
					t.Errorf("cmdInit error = %v, want %q", runErr, want)
				}
				if got := stateOf(t, path); got != beforeFile {
					t.Errorf("project.toml = %+v, want %+v", got, beforeFile)
				}
				if got := stateOf(t, exclude); got != beforeExclude {
					t.Errorf("exclude = %+v, want %+v", got, beforeExclude)
				}
				if _, err := os.Stat(filepath.Dir(path)); errors.Is(err, fs.ErrNotExist) != errors.Is(dirErr, fs.ErrNotExist) {
					t.Errorf(".anjir2 stat error = %v, before %v", err, dirErr)
				}
				if out != "" {
					t.Errorf("stdout = %q, want empty", out)
				}
				return
			}
			if runErr != nil {
				t.Fatalf("cmdInit: %v", runErr)
			}
			if got := stateOf(t, path); got.data != "test_cmd = \""+tc.wantCmd+"\"\n"+tc.file[len("test_cmd = \"\"\n"):] || !strings.Contains(out, "test_cmd: "+tc.wantCmd+"\n") {
				t.Errorf("file %q, output:\n%s", got.data, out)
			}
		})
	}
}
