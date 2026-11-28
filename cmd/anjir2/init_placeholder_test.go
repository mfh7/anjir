package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// placeholderAgain starts a line offered again because it held a placeholder.
const placeholderAgain = "\r\n\r\x1b[KReplace the <...> placeholders. test_cmd: "

// TestPickTestCmdPlaceholder: a line that still holds a <...> placeholder is
// offered again with the value kept; Esc on a detected template fails.
func TestPickTestCmdPlaceholder(t *testing.T) {
	for _, tc := range []struct {
		name, detected, in, want, wantErr string
		again                             int
	}{
		{"enter on a template, then filled", "make <T>", "\r\x7f\x7f\x7fall\r", "make all", "", 1},
		{"esc on a template", "make <T>", "\x1b", "", noTestCmd, 0},
		{"end of input on a template", "make <T>", "", "", noTestCmd, 0},
		{"three templates typed", "go test", " <X>\r\r\r", "", noTestCmd, 2},
		{"redirection is a command", "go test", " < in.txt\r", "go test < in.txt", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			got, err := pickTestCmd(tc.detected, bufio.NewReader(strings.NewReader(tc.in)), &out, 80)
			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if got != tc.want || gotErr != tc.wantErr {
				t.Errorf("pickTestCmd = %q, %q; want %q, %q", got, gotErr, tc.want, tc.wantErr)
			}
			if n := strings.Count(out.String(), placeholderAgain); n != tc.again {
				t.Errorf("placeholder prompt drawn %d times in %q, want %d", n, out.String(), tc.again)
			}
		})
	}
}

// TestEditTestCmdPlaceholder: an edit of an existing test_cmd that still
// holds a placeholder is offered again and never saved.
func TestEditTestCmdPlaceholder(t *testing.T) {
	const other = "base_branch = \"main\"  # kept\n"
	for _, tc := range []struct {
		name, in, wantFile, wantErr string
		again                       int
	}{
		{"template, then filled", " <PKG>\r\x7f\x7f\x7f\x7f\x7f./...\r", `"go test ./..."`, "", 1},
		{"three templates", " <PKG>\r\r\r", `"go test"`, noTestCmd, 2},
		{"template, then esc", " <PKG>\r\x1b", `"go test"`, "", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := initDir(t)
			path := filepath.Join(repo, ".anjir2", "project.toml")
			if err := os.WriteFile(path, []byte("test_cmd = \"go test\"\n"+other), 0o644); err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			err := editTestCmd(repo, bufio.NewReader(strings.NewReader(tc.in)), &out, 80)
			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if gotErr != tc.wantErr {
				t.Errorf("editTestCmd error = %q, want %q", gotErr, tc.wantErr)
			}
			if got, _ := os.ReadFile(path); string(got) != "test_cmd = "+tc.wantFile+"\n"+other {
				t.Errorf("file = %q, want test_cmd = %s", got, tc.wantFile)
			}
			if n := strings.Count(out.String(), placeholderAgain); n != tc.again {
				t.Errorf("placeholder prompt drawn %d times in %q, want %d", n, out.String(), tc.again)
			}
		})
	}
}
