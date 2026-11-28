package testrules_test

import (
	"os"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestMain sets HOME and CLAUDE_CONFIG_DIR to temp directories before any test
// runs, so no test reads or writes the real user's home.
func TestMain(m *testing.M) {
	os.Exit(testenv.Main(m))
}
