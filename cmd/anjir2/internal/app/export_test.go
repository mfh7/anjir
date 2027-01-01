package app

import (
	"os"
	"regexp"
	"time"
)

// promptFileWord matches the word herdr.RunCommand writes for an argument it
// moved to a prompt file: "$(cat '<path>')". Temp paths hold no single quote.
var promptFileWord = regexp.MustCompile(`"\$\(cat '([^']+)'\)"`)

// windowsScriptLine matches the launcher line herdr.RunCommand types on
// Windows. The script path holds no double quote.
var windowsScriptLine = regexp.MustCompile(`powershell\.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "([^"]+\.ps1)"`)

// ExpandPromptFiles returns cmd with the text of every prompt file and
// Windows launcher script it reads appended, so a fake worker finds the report
// instruction however long the temp directory path makes the command line. A
// file it cannot read adds nothing.
func ExpandPromptFiles(cmd string) string {
	for _, m := range promptFileWord.FindAllStringSubmatch(cmd, -1) {
		if b, err := os.ReadFile(m[1]); err == nil {
			cmd += "\n" + string(b)
		}
	}
	for _, m := range windowsScriptLine.FindAllStringSubmatch(cmd, -1) {
		if b, err := os.ReadFile(m[1]); err == nil {
			cmd += "\n" + string(b)
		}
	}
	return cmd
}

// SetHandPaneCloseTimeout replaces the bound of one hand-pane close for a test
// of package app_test, and returns the function that restores it.
func SetHandPaneCloseTimeout(d time.Duration) (restore func()) {
	old := handPaneCloseTimeout
	handPaneCloseTimeout = d
	return func() { handPaneCloseTimeout = old }
}

// SetFreeBytes replaces the free-space reader of the disk guard for a test of
// package app_test, and returns the function that restores the reader.
func SetFreeBytes(f func(path string) (uint64, error)) (restore func()) {
	old := freeBytes
	freeBytes = f
	return func() { freeBytes = old }
}
