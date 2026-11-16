package e2e_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// `anjir2 report T-n -` reads the message from stdin, so an agent can hand in
// free text through a quoted heredoc without the shell touching it.
func TestReportReadsTheMessageFromStdin(t *testing.T) {
	skipUnlessTools(t)
	repo := newFixture(t, "true")
	bin := buildBinary(t)

	l := openLedger(t, repo)
	id, err := l.NewTask("t", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	l.Close()

	msg := "found `a bug` in $(parse)\nsecond line with \"quotes\"\nVERDICT: blocking: parse drops the last byte"
	cmd := testenv.Command(t, bin, repo, "report", id, "-")
	cmd.Stdin = strings.NewReader(msg)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("anjir2 report %s -: %v\n%s", id, err, out)
	}

	files, err := filepath.Glob(filepath.Join(repo, ".anjir2", "inbox", id, "*.txt"))
	if err != nil || len(files) != 1 {
		t.Fatalf("report files = %v, %v; want exactly one", files, err)
	}
	got, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != msg {
		t.Fatalf("report text = %q, want %q", got, msg)
	}

	// The argument form still works.
	runBinary(t, bin, repo, "report", id, "plain text")
}
