package rules

import (
	"os"
	"testing"
)

// TestMain points HOME and CLAUDE_CONFIG_DIR at fresh temp directories before
// any test runs, so no test reads or writes the real user's ~/.anjir2.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "anjir2-home-")
	if err != nil {
		panic(err)
	}
	claude, err := os.MkdirTemp("", "anjir2-claude-")
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("HOME", home); err != nil {
		panic(err)
	}
	if err := os.Setenv("CLAUDE_CONFIG_DIR", claude); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
