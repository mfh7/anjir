package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"
	"github.com/mfh7/anjir/v2/internal/config"
)

// initRawInput puts the terminal in the mode EditLine reads; a test replaces it.
var initRawInput = func() (func(), bool) { return term.RawInput(os.Stdin) }

// initEditTestCmd offers the test_cmd of an existing project.toml on an
// editable line when stdin is a terminal with raw input; otherwise it reads
// nothing and leaves the file to Init.
func initEditTestCmd(repo string, in *bufio.Reader, out io.Writer, terminal bool) error {
	if !terminal {
		return nil
	}
	if _, err := os.Stat(filepath.Join(repo, config.StateDir, "project.toml")); err != nil {
		return nil
	}
	restore, ok := initRawInput()
	if !ok {
		return nil
	}
	defer restore()
	width, _ := term.Size(os.Stdin)
	return editTestCmd(repo, in, out, width)
}

// editTestCmd shows the current test_cmd on an editable line of width columns
// and stores a changed value with config.SetTestCmd. Esc, Ctrl-C or the end of input keep
// the file as it is; on a blank test_cmd, which Load refuses, they cancel init
// (config.InitCancelled) instead of going on to that refusal. A blank line, or one that still holds a <...> placeholder
// (config.HasPlaceholder), is offered again, at most three times in all, as
// init asks for a new test command; after the third nothing is written.
func editTestCmd(repo string, in *bufio.Reader, out io.Writer, width int) error {
	cur, err := config.CurrentTestCmd(repo)
	if err != nil {
		return err
	}
	path := filepath.Join(repo, config.StateDir, "project.toml")
	if strings.ContainsAny(cur, "\r\n") {
		return fmt.Errorf("cannot rewrite test_cmd in %s, nothing written: the value spans several lines; edit the file by hand", path)
	}
	prompt, value := "test_cmd: ", cur
	for range 3 {
		line, ok := term.EditLine(in, out, prompt, value, width)
		if !ok {
			if strings.TrimSpace(cur) == "" {
				return config.InitCancelled(path)
			}
			return nil
		}
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			prompt, value = "A test command is needed. test_cmd: ", ""
		case config.HasPlaceholder(line):
			prompt, value = placeholderPrompt, line
		case line == strings.TrimSpace(cur):
			return nil
		default:
			if err := config.SetTestCmd(repo, line); err != nil {
				return err
			}
			fmt.Fprintf(out, "test_cmd saved: %s\n", line)
			return nil
		}
	}
	return errNoTestCmd
}

// placeholderPrompt offers again a line that still holds a <...> placeholder.
const placeholderPrompt = "Replace the <...> placeholders. test_cmd: "

// errNoTestCmd ends an edit of the test command after three blank lines.
var errNoTestCmd = errors.New("no test command given; nothing written: run anjir2 init again and enter the command that runs this repository's tests")

// initPickTestCmd offers detected, the test command of a new project.toml
// (a user rule's or the built-in detection's, initDetect), on an editable
// line when stdin is a terminal with raw input, and returns the command to
// write. It returns "" (init detects and asks as before) in a pipe, without
// raw input, when project.toml exists, or when nothing is detected.
func initPickTestCmd(repo, detected string, in *bufio.Reader, out io.Writer, terminal bool) (string, error) {
	if !terminal {
		return "", nil
	}
	if _, err := os.Stat(filepath.Join(repo, config.StateDir, "project.toml")); err == nil {
		return "", nil
	}
	if detected == "" {
		return "", nil
	}
	restore, ok := initRawInput()
	if !ok {
		return "", nil
	}
	defer restore()
	width, _ := term.Size(os.Stdin)
	return pickTestCmd(detected, in, out, width)
}

// pickTestCmd shows the detected test command on an editable line of width
// columns and returns the line. Esc, Ctrl-C or the end of input return the
// detected command, or fail when it holds a <...> placeholder. A blank line,
// or one with a placeholder left, is offered again, at most three times in
// all; after the third it fails and nothing is written.
func pickTestCmd(detected string, in *bufio.Reader, out io.Writer, width int) (string, error) {
	prompt, value := "test_cmd: ", detected
	for range 3 {
		line, ok := term.EditLine(in, out, prompt, value, width)
		if !ok {
			if config.HasPlaceholder(detected) {
				return "", errNoTestCmd
			}
			return detected, nil
		}
		switch line = strings.TrimSpace(line); {
		case line == "":
			prompt, value = "A test command is needed. test_cmd: ", ""
		case config.HasPlaceholder(line):
			prompt, value = placeholderPrompt, line
		default:
			return line, nil
		}
	}
	return "", errNoTestCmd
}
