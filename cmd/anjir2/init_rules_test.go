package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/testrules"
)

// TestInitTestRulesFlag: --test-rules writes the example once and prints it;
// a second call keeps the file and prints the example to paste; another
// argument is refused with the usage line.
func TestInitTestRulesFlag(t *testing.T) {
	isolateInitHome(t)
	path := filepath.Join(os.Getenv("HOME"), ".anjir2", "testcmd.toml")
	out := captureStdout(t, func() {
		if err := cmdInit(t.Context(), []string{"--test-rules"}); err != nil {
			t.Fatal(err)
		}
	})
	if want := "wrote " + path + "; edit it to add your rules:\n\n" + testrules.Example; out != want {
		t.Errorf("first output = %q, want %q", out, want)
	}
	if err := os.WriteFile(path, []byte("# mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out = captureStdout(t, func() {
		if err := cmdInit(t.Context(), []string{"--test-rules"}); err != nil {
			t.Fatal(err)
		}
	})
	if want := path + " exists; kept as it is. A ready example to paste:\n\n" + testrules.Example; out != want {
		t.Errorf("second output = %q, want %q", out, want)
	}
	if got, _ := os.ReadFile(path); string(got) != "# mine\n" {
		t.Errorf("rule file = %q, want it kept", got)
	}
	for _, args := range [][]string{{"--x"}, {"--test-rules", "x"}} {
		if err := cmdInit(t.Context(), args); err == nil || err.Error() != "usage: anjir2 init [--test-rules]" {
			t.Errorf("cmdInit(%q) error = %v, want the usage line", args, err)
		}
	}
}

// TestInitUsesUserRule: anjir2 init writes the first matching user rule's
// command before the built-in detection, asks for a template's placeholders,
// falls back to the built-in detection, fails on a broken rule file before
// writing, offers the rule on a terminal line, and keeps an existing file.
func TestInitUsesUserRule(t *testing.T) {
	const ask = "Enter test command (e.g., 'go test ./...', 'npm test', 'pytest'): "
	const rules = "[[rule]]\nmarker = \"ui5.yaml\"\ntest_cmd = \"pnpm unit-test\"\n\n[[rule]]\nmarker = \".abapgit.xml\"\ntest_cmd = \"deploy <OBJ>\"\n"
	for _, tc := range []struct {
		name, rules, marker, existing, stdin string
		terminal                             bool
		wantCmd, wantErr, wantAsk            string
	}{
		{name: "rule beats built-in", rules: rules, marker: "ui5.yaml", wantCmd: "pnpm unit-test"},
		{name: "template asks", rules: rules, marker: ".abapgit.xml", stdin: "deploy ZCL_X\n", wantCmd: "deploy ZCL_X",
			wantAsk: "Template: deploy <OBJ>; replace its <...> placeholders. " + ask + " "},
		{name: "no rule matches", rules: rules, wantCmd: "npm test"},
		{name: "terminal line shows the rule", rules: rules, marker: "ui5.yaml", stdin: "\r", terminal: true, wantCmd: "pnpm unit-test"},
		{name: "broken rule file", rules: "[[rule]]\nmarker = \"/x\"\ntest_cmd = \"y\"\n", marker: "ui5.yaml",
			wantErr: `: rule 1: marker "/x" is absolute; name a path relative to the repository root; fix it or remove the rule`},
		{name: "existing file kept", rules: rules, marker: "ui5.yaml", existing: "test_cmd = \"pytest\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateInitHome(t)
			fakeInitSeams(t, nil, tc.terminal)
			old := initRawInput
			t.Cleanup(func() { initRawInput = old })
			initRawInput = func() (func(), bool) { return func() {}, true }
			rulePath := filepath.Join(os.Getenv("HOME"), ".anjir2", "testcmd.toml")
			if err := os.MkdirAll(filepath.Dir(rulePath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(rulePath, []byte(tc.rules), 0o644); err != nil {
				t.Fatal(err)
			}
			repo := initRepo(t)
			files := map[string]string{"package.json": `{"scripts": {"test": "jest"}}`}
			if tc.marker != "" {
				files[tc.marker] = ""
			}
			if tc.existing != "" {
				files[".anjir2/project.toml"] = tc.existing
			}
			for name, body := range files {
				if err := os.MkdirAll(filepath.Dir(filepath.Join(repo, name)), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(repo)
			setStdin(t, tc.stdin)
			var runErr error
			stderr := captureStderr(t, func() {
				captureStdout(t, func() { runErr = cmdInit(t.Context(), nil) })
			})
			gotErr := ""
			if runErr != nil {
				gotErr = runErr.Error()
			}
			wantErr := ""
			if tc.wantErr != "" {
				wantErr = rulePath + tc.wantErr
			}
			if gotErr != wantErr {
				t.Fatalf("cmdInit error = %q, want %q", gotErr, wantErr)
			}
			if tc.wantAsk != "" && !strings.Contains(stderr, tc.wantAsk) {
				t.Errorf("stderr lacks the question %q:\n%s", tc.wantAsk, stderr)
			}
			got, err := os.ReadFile(filepath.Join(repo, ".anjir2", "project.toml"))
			switch {
			case tc.wantErr != "":
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("project.toml = %q, %v; want none", got, err)
				}
			case tc.existing != "":
				if string(got) != tc.existing {
					t.Errorf("project.toml = %q, want it kept", got)
				}
			default:
				if want := "test_cmd = \"" + tc.wantCmd + "\"\nworktrees_dir = \"\"\nbase_branch = \"\"\n"; err != nil || string(got) != want {
					t.Errorf("project.toml = %q, %v; want %q", got, err, want)
				}
			}
		})
	}
}

// setStdin makes os.Stdin a pipe that holds text, closed after it.
func setStdin(t *testing.T, text string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString(text); err != nil {
		t.Fatal(err)
	}
	w.Close()
	old := os.Stdin
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = old; r.Close() })
}

// captureStderr returns what fn writes to os.Stderr.
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	fn()
	os.Stderr = old
	w.Close()
	return <-done
}
