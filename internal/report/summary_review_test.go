package report

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// reviewInbox writes the given file names into the inbox folder of task and
// returns the inbox directory.
func reviewInbox(t *testing.T, task string, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	folder := filepath.Join(dir, task)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("body"), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

// TestReviewerReportsPicksNewestByStamp pins that ReviewerReports returns the
// reports sorted newest-first and that both .txt and .read forms are found.
func TestReviewerReportsPicksNewestByStamp(t *testing.T) {
	// Newer stamp as .txt, older stamp as .read; both should appear.
	dir := reviewInbox(t, "T-1", "2000.reviewer.txt", "1000.reviewer.read")
	got := ReviewerReports(dir, "T-1")
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].Stamp != 2000 {
		t.Errorf("first stamp = %d, want 2000", got[0].Stamp)
	}
	if got[1].Stamp != 1000 {
		t.Errorf("second stamp = %d, want 1000", got[1].Stamp)
	}
}

// TestReviewerReportsIgnoresWorkerFiles pins that worker and other-role files
// are excluded from ReviewerReports.
func TestReviewerReportsIgnoresWorkerFiles(t *testing.T) {
	dir := reviewInbox(t, "T-1",
		"1000.txt",          // worker unconsumed
		"1000.read",         // worker consumed
		"2000.other.txt",    // another role
		"3000.reviewer.txt", // the only reviewer report
	)
	got := ReviewerReports(dir, "T-1")
	if len(got) != 1 {
		t.Fatalf("len = %d, want 1", len(got))
	}
	if got[0].Stamp != 3000 {
		t.Errorf("stamp = %d, want 3000", got[0].Stamp)
	}
}

// TestReviewSectionClipsBodyPinsThe40LineLimit pins that ReviewSection prints
// at most 40 lines of the body and then "... N more lines".
func TestReviewSectionClipsBody(t *testing.T) {
	// Build a 50-line body.
	var body strings.Builder
	for i := 1; i <= 50; i++ {
		body.WriteString(fmt.Sprintf("line %d\n", i))
	}
	dir := t.TempDir()
	folder := filepath.Join(dir, "T-1")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "1000.reviewer.txt")
	if err := os.WriteFile(path, []byte(body.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := ReviewSection(&out, dir, "T-1"); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	// The path of the newest report must be printed.
	if !strings.Contains(text, path) {
		t.Errorf("output lacks the path %q:\n%s", path, text)
	}
	// The first 40 lines are present.
	for i := 1; i <= 40; i++ {
		if !strings.Contains(text, fmt.Sprintf("line %d", i)) {
			t.Errorf("output lacks line %d:\n%s", i, text)
		}
	}
	// Lines 41-50 are clipped.
	if strings.Contains(text, "line 41") {
		t.Errorf("output contains line 41, want it clipped:\n%s", text)
	}
	// The clip marker is present with the right count.
	wantMarker := "... 10 more lines"
	if !strings.Contains(text, wantMarker) {
		t.Errorf("output lacks %q:\n%s", wantMarker, text)
	}
}

// TestReviewSectionShortBodyNoClip pins that a body of exactly 40 lines is
// printed in full with no clip marker.
func TestReviewSectionShortBodyNoClip(t *testing.T) {
	var body strings.Builder
	for i := 1; i <= 40; i++ {
		body.WriteString(fmt.Sprintf("line %d\n", i))
	}
	dir := t.TempDir()
	folder := filepath.Join(dir, "T-1")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "1000.reviewer.txt")
	if err := os.WriteFile(path, []byte(body.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := ReviewSection(&out, dir, "T-1"); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, "line 40") {
		t.Errorf("output lacks line 40:\n%s", text)
	}
	if strings.Contains(text, "more lines") {
		t.Errorf("output has a clip marker, want none:\n%s", text)
	}
}

// TestReviewSectionNoReportsPinsNoOutput pins that ReviewSection writes nothing
// and returns nil when the task has no reviewer reports.
func TestReviewSectionNoReports(t *testing.T) {
	dir := reviewInbox(t, "T-1") // no reviewer files
	var out bytes.Buffer
	if err := ReviewSection(&out, dir, "T-1"); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Errorf("output = %q, want empty", out.String())
	}
}

// TestReviewSectionNoTaskFolder pins that ReviewSection writes nothing when the
// task's folder does not exist in the inbox.
func TestReviewSectionNoTaskFolder(t *testing.T) {
	dir := t.TempDir() // inbox with no task folder at all
	var out bytes.Buffer
	if err := ReviewSection(&out, dir, "T-missing"); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Errorf("output = %q, want empty", out.String())
	}
}

// TestReviewSectionListsOlderReports pins that older reviewer reports are
// listed by path after the newest report's body.
func TestReviewSectionListsOlderReports(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "T-1")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	newPath := filepath.Join(folder, "2000.reviewer.txt")
	olderPath := filepath.Join(folder, "1000.reviewer.read")
	if err := os.WriteFile(newPath, []byte("new body"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(olderPath, []byte("older body"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := ReviewSection(&out, dir, "T-1"); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	// The newest path is printed with its body.
	if !strings.Contains(text, newPath) || !strings.Contains(text, "new body") {
		t.Errorf("output lacks the newest report:\n%s", text)
	}
	// The older path is listed.
	if !strings.Contains(text, olderPath) {
		t.Errorf("output lacks the older path %q:\n%s", olderPath, text)
	}
	// The older body is not printed, only its path.
	if strings.Contains(text, "older body") {
		t.Errorf("output printed the older body, want path only:\n%s", text)
	}
}
