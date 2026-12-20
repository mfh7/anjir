package main

import (
	"strings"
	"testing"
)

// TestGcArgsParsesFlags: --project takes a directory value, --closed is a
// flag, a flag is never swallowed as the --project value, leftovers are
// refused, and --project without a value is refused before any run.
func TestGcArgsParsesFlags(t *testing.T) {
	project, hasProject, closed, rest, err := gcArgs([]string{"--project", "/x", "--closed"})
	if err != nil || project != "/x" || !hasProject || !closed || len(rest) != 0 {
		t.Fatalf("gcArgs = %q, %v, %v, %q, %v", project, hasProject, closed, rest, err)
	}
	if _, _, _, _, err := gcArgs([]string{"--project", "--closed"}); err == nil || err.Error() != "--project needs a value; "+gcUsage {
		t.Errorf("gcArgs(--project --closed) err = %v, want the flag-refusal of the swallowed value", err)
	}
	if _, _, _, _, err := gcArgs([]string{"--project"}); err == nil || err.Error() != "--project needs a value; "+gcUsage {
		t.Errorf("gcArgs(--project) err = %v, want the missing-value refusal", err)
	}
	if _, _, _, rest, err := gcArgs([]string{"stray"}); err != nil || len(rest) != 1 {
		t.Fatalf("gcArgs(stray) = %q, %v, want the leftover kept for cmdGc to refuse", rest, err)
	}
}

// TestYesReader: the command's real y/N path confirms only a lone y
// (case-insensitive); n, a word, an empty line and EOF all refuse.
func TestYesReader(t *testing.T) {
	ask := yesReader(strings.NewReader("y\nn\nmaybe\n"))
	if !ask("/wt/T-1", "T-1") {
		t.Errorf("y refused, want a confirmation")
	}
	if ask("/wt/T-2", "T-2") {
		t.Errorf("n confirmed, want a refusal")
	}
	if ask("/wt/T-3", "T-3") {
		t.Errorf("maybe confirmed, want a refusal")
	}
	if ask("/wt/T-4", "T-4") {
		t.Errorf("EOF confirmed, want a refusal")
	}
}
