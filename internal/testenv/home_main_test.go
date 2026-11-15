package testenv

import (
	"os"
	"testing"
)

// TestMain sets HOME and CLAUDE_CONFIG_DIR to temp directories before any test
// runs, so no test reads or writes the real user's home.
func TestMain(m *testing.M) {
	os.Exit(Main(m))
}
