package app_test

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// TestBriefCheckReportShaOfBytes: the report carries the sha256 of the file's
// bytes, so a later part can name the brief it checked.
func TestBriefCheckReportShaOfBytes(t *testing.T) {
	text := []byte("# brief\n")
	parse := func([]string) (app.BriefLaunch, []error) {
		return app.BriefLaunch{Scope: []string{"a.go"}}, nil
	}
	rep, err := app.BriefCheck(t.TempDir(), text, parse)
	if err != nil {
		t.Fatalf("BriefCheck: %v", err)
	}
	const want = "e97f4b00c2adea6196e192f025116d6b6bcb213175cd65c656d236d1a3163db8"
	if rep.SHA != want {
		t.Errorf("sha = %q, want %q", rep.SHA, want)
	}
	var b strings.Builder
	if err := rep.Print(&b, "/x/brief.md"); err != nil {
		t.Fatalf("Print: %v", err)
	}
	if !strings.Contains(b.String(), "sha256 "+want) {
		t.Errorf("report lacks the sha256 of the bytes:\n%s", b.String())
	}
}
