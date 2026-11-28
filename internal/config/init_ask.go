package config

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// askTestCmd asks for the test command through ask. A blank answer, or one
// that still holds a <...> placeholder, is asked again, at most maxTestCmdAsks
// times in all, because Load refuses a blank test_cmd. An answer with an
// escape byte (Esc, or an arrow key, typed on a line the terminal reads whole)
// cancels init; the end of input before a command fails with endOfInput.
// configPath is the file the error texts name.
func askTestCmd(ask func(string) (string, error), prompt, configPath string) (string, error) {
	if ask == nil {
		return "", fmt.Errorf("no test command detected and no ask function provided")
	}
	for range maxTestCmdAsks {
		answer, err := ask(prompt)
		switch {
		case errors.Is(err, io.EOF):
			return "", endOfInput(configPath)
		case err != nil:
			return "", fmt.Errorf("failed to get test command: %w", err)
		case strings.ContainsRune(answer, '\x1b'):
			return "", InitCancelled(configPath)
		}
		testCmd := strings.TrimSpace(answer)
		switch {
		case testCmd != "" && !HasPlaceholder(testCmd):
			return testCmd, nil
		case testCmd != "":
			prompt = "Replace the <...> placeholders. " + testCmdPrompt
		default:
			prompt = "A test command is needed. " + testCmdPrompt
		}
	}
	return "", errors.New("no test command given; nothing written: run anjir2 init again and enter the command that runs this repository's tests")
}

// errBlankTestCmd is Load's error for a blank or missing test_cmd in a file
// that passes every other check; loadOrAsk matches it with errors.Is.
var errBlankTestCmd = errors.New("test_cmd is required and cannot be empty")

// loadOrAsk loads an existing project.toml. Only when Load fails with
// errBlankTestCmd (an older init wrote such files) does it ask for the command
// through ask, as init does for a new file, and store it with SetTestCmd,
// which keeps every other line; any other Load error, or a nil ask, is
// returned before any question or write. A test_cmd another init stored while
// this one was asking is kept (errWrittenWhileAsking), as for a new file.
func loadOrAsk(repoRoot, configPath string, ask func(string) (string, error)) (Project, error) {
	p, err := Load(repoRoot)
	if !errors.Is(err, errBlankTestCmd) || ask == nil {
		return p, err
	}
	testCmd, err := askTestCmd(ask, testCmdPrompt, configPath)
	if err != nil {
		return Project{}, err
	}
	if now, err := CurrentTestCmd(repoRoot); err != nil || strings.TrimSpace(now) != "" {
		return Project{}, errWrittenWhileAsking(configPath)
	}
	if err := SetTestCmd(repoRoot, testCmd); err != nil {
		return Project{}, err
	}
	return Load(repoRoot)
}

// InitCancelled is the error of an init the user cancelled at the test
// command (Esc, or Ctrl-C on an edited line): nothing is written.
func InitCancelled(configPath string) error {
	return fmt.Errorf("init cancelled; nothing written: run anjir2 init again and enter the command that runs this repository's tests, or set test_cmd in %s", configPath)
}

// endOfInput is the error of an init whose input ended before a test command
// was given, such as a stdin of /dev/null: nothing is written.
func endOfInput(configPath string) error {
	return fmt.Errorf("no test command given; nothing written: the input ended before a test command; run anjir2 init on a terminal, give the command on stdin (echo 'go test ./...' | anjir2 init) or set test_cmd in %s", configPath)
}
