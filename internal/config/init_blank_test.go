package config_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestInitAsksForBlankTestCmd: init on a project.toml whose test_cmd is blank
// or missing asks for the command as for a new file and rewrites only the
// test_cmd line; a newline-only answer counts as blank; the end of input, Esc
// or three blanks write nothing; a file with a command, a missing ask, or a
// file with any other Load error is never asked and stays byte for byte.
func TestInitAsksForBlankTestCmd(t *testing.T) {
	const rest = "worktrees_dir = \"\"\nbase_branch = \"\"  # kept\n"
	const noCmd = "no test command given; nothing written: run anjir2 init again and enter the command that runs this repository's tests"
	for _, tc := range []struct {
		name, file string
		answers    []string
		eof, noAsk bool
		nilAsk     bool
		loadErr    bool
		wantCmd    string
		wantFile   string
		wantErr    func(path string) string
	}{
		{name: "blank asked and set", file: "test_cmd = \"\"\n" + rest, answers: []string{" make test "}, wantCmd: "make test", wantFile: "test_cmd = \"make test\"\n" + rest},
		{name: "newline only is blank", file: "test_cmd = \"\"\n" + rest, answers: []string{"\n", "make test"}, wantCmd: "make test", wantFile: "test_cmd = \"make test\"\n" + rest},
		{name: "other decode error not asked", file: "test_cmd = \"\"\nworktrees_dir = 42\n", noAsk: true, loadErr: true, wantFile: "test_cmd = \"\"\nworktrees_dir = 42\n"},
		{name: "other check error not asked", file: "test_cmd = \"\"\nstall_after_minutes = 0\n", noAsk: true, loadErr: true, wantFile: "test_cmd = \"\"\nstall_after_minutes = 0\n"},
		{name: "missing line added first", file: rest, answers: []string{"", "pytest"}, wantCmd: "pytest", wantFile: "test_cmd = \"pytest\"\n" + rest},
		{name: "end of input", file: "test_cmd = \"\"\n" + rest, eof: true, wantFile: "test_cmd = \"\"\n" + rest, wantErr: func(path string) string {
			return "no test command given; nothing written: the input ended before a test command; run anjir2 init on a terminal, give the command on stdin (echo 'go test ./...' | anjir2 init) or set test_cmd in " + path
		}},
		{name: "esc cancels", file: "test_cmd = \"\"\n" + rest, answers: []string{"\x1b"}, wantFile: "test_cmd = \"\"\n" + rest, wantErr: func(path string) string {
			return "init cancelled; nothing written: run anjir2 init again and enter the command that runs this repository's tests, or set test_cmd in " + path
		}},
		{name: "three blanks", file: "test_cmd = \"\"\n" + rest, answers: []string{"", " ", ""}, wantFile: "test_cmd = \"\"\n" + rest, wantErr: func(string) string { return noCmd }},
		{name: "a command is kept", file: "test_cmd = \"go test\"\n", noAsk: true, wantCmd: "go test", wantFile: "test_cmd = \"go test\"\n"},
		{name: "no ask keeps Load's error", file: "test_cmd = \"\"\n", nilAsk: true, wantFile: "test_cmd = \"\"\n", wantErr: func(path string) string {
			return "test_cmd is required and cannot be empty: set test_cmd in " + path
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ".anjir2", "project.toml")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.file), 0o644); err != nil {
				t.Fatal(err)
			}
			asked := 0
			ask := func(string) (string, error) {
				if tc.noAsk {
					t.Fatal("asked for a test command")
				}
				if tc.eof {
					return "", io.EOF
				}
				asked++
				return tc.answers[asked-1], nil
			}
			askFn := ask
			if tc.nilAsk {
				askFn = nil
			}
			want := ""
			if tc.wantErr != nil {
				want = tc.wantErr(path)
			}
			if tc.loadErr {
				_, lerr := config.Load(dir)
				if lerr == nil || strings.HasPrefix(lerr.Error(), "test_cmd is required") {
					t.Fatalf("Load error = %v, want an error other than the blank test_cmd", lerr)
				}
				want = lerr.Error()
			}
			p, err := config.Init(dir, askFn)
			if want != "" {
				if err == nil || err.Error() != want {
					t.Errorf("Init error = %v, want %q", err, want)
				}
			} else if err != nil {
				t.Errorf("Init: %v", err)
			} else if p.TestCmd != tc.wantCmd {
				t.Errorf("TestCmd = %q, want %q", p.TestCmd, tc.wantCmd)
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != tc.wantFile {
				t.Errorf("file = %q, %v; want %q", got, err, tc.wantFile)
			}
		})
	}
}

// TestInitBlankUnparsedNotAsked: a project.toml that does not parse is never
// asked about; Load's parse error stands and the file is kept.
func TestInitBlankUnparsedNotAsked(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".anjir2", "project.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const bad = "test_cmd = \n"
	if err := os.WriteFile(path, []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	_, want := config.Load(dir)
	_, err := config.Init(dir, func(string) (string, error) { t.Fatal("asked for a test command"); return "", nil })
	if want == nil || err == nil || err.Error() != want.Error() {
		t.Errorf("Init error = %v, want Load's %v", err, want)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != bad {
		t.Errorf("file = %q, %v; want %q", got, err, bad)
	}
}

// TestInitBlankWrittenWhileAsking: a test_cmd another init stored while this
// one was asking is kept byte for byte, and this run says so and writes nothing.
func TestInitBlankWrittenWhileAsking(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".anjir2", "project.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("test_cmd = \"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const other = "test_cmd = \"other run\"\n"
	_, err := config.Init(dir, func(string) (string, error) {
		if err := os.WriteFile(path, []byte(other), 0o644); err != nil {
			t.Fatal(err)
		}
		return "make test", nil
	})
	want := path + " was written while init was asking, perhaps by another anjir2 init; it is kept and this run wrote nothing"
	if err == nil || err.Error() != want {
		t.Errorf("Init error = %v, want %q", err, want)
	}
	if got, rerr := os.ReadFile(path); rerr != nil || string(got) != other {
		t.Errorf("project.toml = %q, %v; want %q", got, rerr, other)
	}
}

// TestLoadReportsBlankTestCmdLast: Load reports a blank test_cmd only after
// its other checks, so another error wins; and before the retired
// quota_threshold, so LoadForRead still refuses a blank test_cmd instead of
// warning about that key.
func TestLoadReportsBlankTestCmdLast(t *testing.T) {
	for _, tc := range []struct {
		name, file string
		forRead    bool
		want       func(path string) string
	}{
		{"another check wins", "test_cmd = \"\"\nworker_timeout_minutes = 0\n", false, func(string) string {
			return "worker_timeout_minutes must be between 1 and 240, got 0"
		}},
		{"blank before the retired key", "test_cmd = \"\"\nquota_threshold = 0.5\n", true, func(path string) string {
			return "test_cmd is required and cannot be empty: set test_cmd in " + path
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, ".anjir2", "project.toml")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.file), 0o644); err != nil {
				t.Fatal(err)
			}
			var err error
			if tc.forRead {
				_, _, err = config.LoadForRead(dir)
			} else {
				_, err = config.Load(dir)
			}
			if want := tc.want(path); err == nil || err.Error() != want {
				t.Errorf("error = %v, want %q", err, want)
			}
		})
	}
}
