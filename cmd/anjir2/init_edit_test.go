package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const noTestCmd = "no test command given; nothing written: run anjir2 init again and enter the command that runs this repository's tests"

// TestEditTestCmd: edits, keeps and blank lines, with the file bytes after
// each.
func TestEditTestCmd(t *testing.T) {
	const other = "base_branch = \"main\"  # kept\n"
	for _, tc := range []struct {
		name, test, in, wantFile, wantOut, wantErr string
	}{
		{"edit the end", `"go test ./..."`, "\x7f\x7f\x7fpkg/...\r", `"go test ./pkg/..."`, "test_cmd saved: go test ./pkg/...\n", ""},
		{"enter keeps", `"go test ./..."`, "\r", `"go test ./..."`, "", ""},
		{"esc keeps", `"go test ./..."`, "xx\x1b", `"go test ./..."`, "", ""},
		{"end of input keeps", `"go test ./..."`, "xx", `"go test ./..."`, "", ""},
		{"blank value filled", `""`, "make test\r", `"make test"`, "test_cmd saved: make test\n", ""},
		{"cleared, then a command", `"go test"`, "\x7f\x7f\x7f\x7f\x7f\x7f\x7f\rpytest\r", `"pytest"`, "test_cmd saved: pytest\n", ""},
		{"three blanks", `""`, "\r \r\r", `""`, "", noTestCmd},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initDir(t)
			path := filepath.Join(repo, ".anjir2", "project.toml")
			if err := os.WriteFile(path, []byte("test_cmd = "+tc.test+"\n"+other), 0o644); err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			err := editTestCmd(repo, bufio.NewReader(strings.NewReader(tc.in)), &out, 80)
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || err.Error() != tc.wantErr) {
				t.Errorf("editTestCmd error = %v, want %q", err, tc.wantErr)
			}
			if got, _ := os.ReadFile(path); string(got) != "test_cmd = "+tc.wantFile+"\n"+other {
				t.Errorf("file = %q, want test_cmd = %s", got, tc.wantFile)
			}
			if i := strings.LastIndex(out.String(), "\r\n"); out.String()[i+2:] != tc.wantOut {
				t.Errorf("output after the last line = %q, want %q", out.String()[i+2:], tc.wantOut)
			}
		})
	}
}

// TestEditTestCmdRefuses: a project.toml that does not parse, or whose
// test_cmd spans lines, fails before anything is drawn or read; a quoted
// test_cmd key is refused after the edit; each leaves the file byte for byte.
func TestEditTestCmdRefuses(t *testing.T) {
	for _, tc := range []struct {
		name, body, in, wantErr string
		drawn                   bool
	}{
		{"does not parse", "this is = not [toml\n", "x\r", "failed to parse ", false},
		{"multi-line value", "test_cmd = \"\"\"go test\n# closing \"\"\"\nbase_branch = \"main\"\n", "x\r", "cannot rewrite test_cmd in ", false},
		{"quoted key", "\"test_cmd\" = \"go test\"\n", "x\r", "cannot rewrite test_cmd in ", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initDir(t)
			path := filepath.Join(repo, ".anjir2", "project.toml")
			if err := os.WriteFile(path, []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			in := bufio.NewReader(strings.NewReader(tc.in))
			err := editTestCmd(repo, in, &out, 80)
			if err == nil || !strings.HasPrefix(err.Error(), tc.wantErr+path) {
				t.Errorf("editTestCmd error = %v, want it to start with %q", err, tc.wantErr+path)
			}
			if drawn := out.Len() > 0; drawn != tc.drawn {
				t.Errorf("drawn %q, want drawn %v", out.String(), tc.drawn)
			}
			if rest, _ := in.ReadString('\r'); !tc.drawn && rest != tc.in {
				t.Errorf("input read before the refusal: rest %q", rest)
			}
			if got, _ := os.ReadFile(path); string(got) != tc.body {
				t.Errorf("file = %q, want it unchanged", got)
			}
		})
	}
}

// TestEditTestCmdPrompts: the first line shows "test_cmd: " and the current
// value; after a blank line the prompt says a command is needed.
func TestEditTestCmdPrompts(t *testing.T) {
	repo := initDir(t)
	path := filepath.Join(repo, ".anjir2", "project.toml")
	if err := os.WriteFile(path, []byte("test_cmd = \"go test\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	in := strings.Repeat("\x7f", 7) + "\r\x1b"
	if err := editTestCmd(repo, bufio.NewReader(strings.NewReader(in)), &out, 80); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\r\x1b[Ktest_cmd: go test", "\r\x1b[KA test command is needed. test_cmd: \r\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output %q lacks %q", out.String(), want)
		}
	}
}

// TestInitEditTestCmdOffer: the edit is offered only on a terminal, with raw
// input, for an existing project.toml; otherwise nothing is read.
func TestInitEditTestCmdOffer(t *testing.T) {
	for _, tc := range []struct {
		name            string
		terminal, raw   bool
		file, wantFirst bool
	}{
		{"terminal with a file", true, true, true, true},
		{"pipe", false, true, true, false},
		{"no raw input", true, false, true, false},
		{"no project.toml", true, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initDir(t)
			path := filepath.Join(repo, ".anjir2", "project.toml")
			if tc.file {
				if err := os.WriteFile(path, []byte("test_cmd = \"go test\"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			old := initRawInput
			t.Cleanup(func() { initRawInput = old })
			restored := false
			initRawInput = func() (func(), bool) { return func() { restored = true }, tc.raw }
			in := bufio.NewReader(strings.NewReader("x\rrest\n"))
			var out strings.Builder
			if err := initEditTestCmd(repo, in, &out, tc.terminal); err != nil {
				t.Fatal(err)
			}
			rest, _ := in.ReadString('\n')
			if edited := rest == "rest\n"; edited != tc.wantFirst {
				t.Errorf("edit offered = %v (rest %q), want %v", edited, rest, tc.wantFirst)
			}
			if tc.wantFirst && !restored {
				t.Error("terminal not restored after the edit")
			}
		})
	}
}

// TestInitEditsTestCmdOnTerminal: anjir2 init on a terminal, in a repository
// with project.toml, offers the test_cmd for editing before the rest of init,
// and init goes on with the stored value.
func TestInitEditsTestCmdOnTerminal(t *testing.T) {
	isolateInitHome(t)
	fakeInitSeams(t, nil, true)
	old := initRawInput
	t.Cleanup(func() { initRawInput = old })
	initRawInput = func() (func(), bool) { return func() {}, true }
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	t.Chdir(repo)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString("\x7f\x7f\x7f\x7fmake test\r"); err != nil {
		t.Fatal(err)
	}
	w.Close()
	oldStdin := os.Stdin
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = oldStdin })
	out := captureStdout(t, func() {
		if err := cmdInit(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, "test_cmd: make test\n") {
		t.Errorf("output lacks the edited test_cmd:\n%s", out)
	}
	if got, err := os.ReadFile(filepath.Join(repo, ".anjir2", "project.toml")); err != nil || !strings.HasPrefix(string(got), "test_cmd = \"make test\"\n") {
		t.Errorf("project.toml = %q, %v", got, err)
	}
}
