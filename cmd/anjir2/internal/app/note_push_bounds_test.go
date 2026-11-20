package app

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/usage"
)

// boundsGit runs git in dir and fails the test on any error.
func boundsGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

// boundsPushFixture is a repository on main whose remote is a bare repository
// under the same temp root and holds the first commit; the local head is one
// newer commit the remote does not have.
type boundsPushFixture struct {
	repo   string
	remote string
	head   string
}

func newBoundsPushFixture(t *testing.T) boundsPushFixture {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	remote := filepath.Join(root, "remote.git")
	for _, d := range []string{repo, remote} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	boundsGit(t, remote, "init", "--bare", "-b", "main")
	boundsGit(t, repo, "init", "-b", "main")
	boundsGit(t, repo, "config", "user.name", "Test")
	boundsGit(t, repo, "config", "user.email", "test@example.com")
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	project := "test_cmd = \"true\"\nbase_branch = \"main\"\n"
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(project), 0o644); err != nil {
		t.Fatal(err)
	}
	// The ledger the push records lands under .anjir2, so it must not dirty
	// the tree the push checks.
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(".anjir2/*.db\n.anjir2/*.db-*\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	boundsGit(t, repo, "add", "-A")
	boundsGit(t, repo, "commit", "-m", "first")
	boundsGit(t, repo, "remote", "add", "origin", remote)
	boundsGit(t, repo, "push", "origin", "main")
	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	boundsGit(t, repo, "commit", "-am", "second")
	return boundsPushFixture{repo: repo, remote: remote, head: boundsGit(t, repo, "rev-parse", "HEAD")}
}

// TestNoteAtMaxBytes: a note of exactly NoteMaxBytes bytes is kept whole, and
// one byte more is refused.
func TestNoteAtMaxBytes(t *testing.T) {
	repo := t.TempDir()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	id, err := l.NewTask("Fix x", "reviewed", "t/1-fix-x")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	a := New(Opts{})

	at := strings.Repeat("x", NoteMaxBytes)
	path, err := a.Note(repo, id, "architect", []byte(at), false, false)
	if err != nil {
		t.Fatalf("Note of exactly NoteMaxBytes bytes: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != at {
		t.Fatalf("note = %d bytes, want the whole %d", len(data), NoteMaxBytes)
	}

	if _, err := a.Note(repo, id, "architect", []byte(at+"x"), false, false); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("Note of NoteMaxBytes+1 bytes: error = %v, want it to contain %q", err, "exceeds")
	}
	entries, err := os.ReadDir(filepath.Join(repo, ".anjir2", "inbox", id))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("inbox holds %d files, want only the accepted note", len(entries))
	}
}

// TestNoteFromAtMaxRunes: a sender of exactly noteFromMaxRunes runes is kept
// whole, one rune more is cut to the limit. Valid UTF-8 only: see the A7
// report's equivalent for mutant note.go:82.
func TestNoteFromAtMaxRunes(t *testing.T) {
	at := strings.Repeat("a", noteFromMaxRunes)
	if got := noteFrom(at); got != at {
		t.Fatalf("noteFrom of %d runes = %q, want it whole", noteFromMaxRunes, got)
	}
	want := strings.Repeat("b", noteFromMaxRunes)
	if got := noteFrom(strings.Repeat("b", noteFromMaxRunes+1)); got != want {
		t.Fatalf("noteFrom of %d runes = %q, want the first %d", noteFromMaxRunes+1, got, noteFromMaxRunes)
	}
}

// TestSpecTicketsFirstEventAndZero: a plan dispatch event at index 0 is read,
// a count of zero counts, and a negative count is skipped.
func TestSpecTicketsFirstEventAndZero(t *testing.T) {
	n, ok := specTickets([]ledger.Event{{Kind: "dispatch", Line: "plan: 2 tickets: a, b"}})
	if n != 2 || !ok {
		t.Fatalf("plan event at index 0 = (%d, %v), want (2, true)", n, ok)
	}
	n, ok = specTickets([]ledger.Event{{Kind: "dispatch", Line: "plan: 0 tickets: "}})
	if n != 0 || !ok {
		t.Fatalf("plan event with zero tickets = (%d, %v), want (0, true)", n, ok)
	}
	if n, ok := specTickets([]ledger.Event{{Kind: "dispatch", Line: "plan: -3 tickets: a"}}); n != 0 || ok {
		t.Fatalf("plan event with a negative count = (%d, %v), want it skipped", n, ok)
	}
}

// TestCutRunesAtLength: a string of exactly n runes comes back whole, a longer
// one loses its tail. Valid UTF-8 only: see the A7 report's equivalent for
// mutant notify.go:196.
func TestCutRunesAtLength(t *testing.T) {
	s := "héllo12" // 7 runes, 8 bytes
	if got := cutRunes(s, 7); got != s {
		t.Fatalf("cutRunes of exactly n runes = %q, want %q", got, s)
	}
	if got := cutRunes(s, 6); got != "héllo1" {
		t.Fatalf("cutRunes(s, 6) = %q, want the first 6 runes", got)
	}
}

// TestParseDecisionIDBarePrefix: the "D-" prefix alone is not an id, and one
// digit after it is.
func TestParseDecisionIDBarePrefix(t *testing.T) {
	if got, err := ParseDecisionID("D-7"); err != nil || got != 7 {
		t.Fatalf("ParseDecisionID(\"D-7\") = %d, %v; want 7, nil", got, err)
	}
	if _, err := ParseDecisionID("D-"); err == nil || !strings.Contains(err.Error(), `"D-"`) {
		t.Fatalf("ParseDecisionID(\"D-\") error = %v, want it to quote D-", err)
	}
}

// TestPaneQueuePendingCounts: Pending counts a pane's queued messages, and a
// repository with no ledger has none pending and nothing created.
func TestPaneQueuePendingCounts(t *testing.T) {
	repo := t.TempDir()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct{ pane, text string }{
		{"p1", "one"}, {"p1", "two"}, {"p2", "three"},
	} {
		if err := l.EnqueuePaneMessage(m.pane, "manager", m.text, time.Now()); err != nil {
			t.Fatalf("EnqueuePaneMessage: %v", err)
		}
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	q := ledgerPaneQueue{repo: repo}
	for pane, want := range map[string]int{"p1": 2, "p2": 1, "p3": 0} {
		if n, err := q.Pending(pane); err != nil || n != want {
			t.Errorf("Pending(%q) = %d, %v; want %d, nil", pane, n, err, want)
		}
	}

	bare := t.TempDir()
	if n, err := (ledgerPaneQueue{repo: bare}).Pending("p1"); err != nil || n != 0 {
		t.Errorf("Pending without a ledger = %d, %v; want 0, nil", n, err)
	}
	if _, err := os.Stat(filepath.Join(bare, ledgerPath)); err == nil {
		t.Error("Pending created a ledger")
	}
}

// TestPushFailureMessageWithoutApproval: a failed push with approval 0 names
// no approval; with an approval it says the approval stays unused.
func TestPushFailureMessageWithoutApproval(t *testing.T) {
	f := newBoundsPushFixture(t)
	a := New(Opts{})
	id, err := a.AddDecision(f.repo, "May I push?", "push "+f.head, "user", "")
	if err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	boundsGit(t, f.repo, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "missing.git"))

	_, err = a.PushNoApproval(f.repo)
	if err == nil {
		t.Fatal("push to a missing remote succeeded")
	}
	if !strings.Contains(err.Error(), "failed") {
		t.Errorf("error = %v, want the failed-push error", err)
	}
	if strings.Contains(err.Error(), "is not used") {
		t.Errorf("error = %v, want no approval named as unused", err)
	}

	_, err = a.Push(f.repo, id)
	if err == nil {
		t.Fatal("push to a missing remote succeeded")
	}
	for _, want := range []string{"failed", fmt.Sprintf("D-%d", id), "is not used"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want it to contain %q", err, want)
		}
	}
}

// TestCheckNamesHeadSecondWord: an answer whose first sha-like word is not the
// head still passes on a later word, and a miss lists every word.
func TestCheckNamesHeadSecondWord(t *testing.T) {
	head := "abcdef1234567890abcdef1234567890abcdef12"
	if err := checkNamesHead(5, "ship 1234567 "+head[:10], head); err != nil {
		t.Fatalf("answer naming the head in its second word: %v", err)
	}
	err := checkNamesHead(5, "use 1234567 and 89abcde now", head)
	if err == nil {
		t.Fatal("an answer that names no head prefix returned nil")
	}
	for _, want := range []string{"1234567", "89abcde", head} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want it to list %q", err, want)
		}
	}
}

// TestListReturnsTasks: List returns the tasks the repository's ledger holds.
func TestListReturnsTasks(t *testing.T) {
	repo := t.TempDir()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	id, err := l.NewTask("List me", "one-shot", "b/1")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	tasks, err := New(Opts{}).List(repo)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(tasks) != 1 || tasks[0].ID != id || tasks[0].Title != "List me" {
		t.Fatalf("tasks = %+v, want the one task %s", tasks, id)
	}
}

// TestSetArchitectPaneLeadingSpace: whitespace at index 0 is refused too, and
// a pane id without whitespace is stored.
func TestSetArchitectPaneLeadingSpace(t *testing.T) {
	repo := t.TempDir()
	// Storing an architect pane now asks herdr for its owner; the fake answers
	// it as an unknown pane, so the label step runs no real herdr.
	var stderr bytes.Buffer
	a := New(Opts{Herdr: &seatLabelRunner{}, HerdrBin: "/nonexistent/anjir2-tests-must-not-run-herdr", Stderr: &stderr})
	err := a.Set(repo, architectPaneKey, " w1:p2")
	if err == nil || !strings.Contains(err.Error(), "whitespace") {
		t.Fatalf("Set of a value with leading whitespace: error = %v, want the whitespace refusal", err)
	}
	if v, ok, err := a.Get(repo, architectPaneKey); err != nil || ok || v != "" {
		t.Fatalf("Get after the refusal = %q, %v, %v; want nothing stored", v, ok, err)
	}
	if err := a.Set(repo, architectPaneKey, "w1:p2"); err != nil {
		t.Fatalf("Set of a pane id without whitespace: %v", err)
	}
	if v, ok, err := a.Get(repo, architectPaneKey); err != nil || !ok || v != "w1:p2" {
		t.Fatalf("Get = %q, %v, %v; want w1:p2 stored", v, ok, err)
	}
	if lines := seatLabelLines(stderr.String()); len(lines) != 1 || !strings.Contains(lines[0], "architect pane not labelled") {
		t.Fatalf("stderr = %q, want one line saying the architect pane was not labelled", stderr.String())
	}
}

// TestActorListNames: a project with no actors says so, two actors are named
// in order.
func TestActorListNames(t *testing.T) {
	if got := actorList(config.Project{}); got != "no actors" {
		t.Fatalf("actorList with no actors = %q, want %q", got, "no actors")
	}
	p := config.Project{Actors: []config.Actor{{Name: "a"}, {Name: "b"}}}
	if got := actorList(p); got != "a, b" {
		t.Fatalf("actorList of two actors = %q, want %q", got, "a, b")
	}
}

// TestReviewerLocatorSetting: no ledger, an unset and an empty setting give
// the empty locator; a set one names the reviewer's home.
func TestReviewerLocatorSetting(t *testing.T) {
	p := config.Project{}
	key := "seat." + p.Role(config.RoleReviewer) + ".claude-home"
	if got := reviewerLocator(nil, p); got != (usage.Locator{}) {
		t.Fatalf("reviewerLocator(nil) = %+v, want the empty locator", got)
	}
	l := boardTestLedger(t)
	if err := l.SetSetting(key, "/claude/reviewer"); err != nil {
		t.Fatal(err)
	}
	if got := reviewerLocator(l, p); got.WriterHome != "/claude/reviewer" {
		t.Fatalf("reviewerLocator with the setting set = %+v, want WriterHome /claude/reviewer", got)
	}
	fresh := boardTestLedger(t)
	if got := reviewerLocator(fresh, p); got != (usage.Locator{}) {
		t.Fatalf("reviewerLocator with the setting unset = %+v, want the empty locator", got)
	}
	if err := fresh.SetSetting(key, ""); err != nil {
		t.Fatal(err)
	}
	if got := reviewerLocator(fresh, p); got != (usage.Locator{}) {
		t.Fatalf("reviewerLocator with an empty setting = %+v, want the empty locator", got)
	}
}

// TestTwoDigitsZeroes: both bounds of each digit hold at zero and nine, and
// letters or a short string are not two digits.
func TestTwoDigitsZeroes(t *testing.T) {
	for _, s := range []string{"00", "09", "90"} {
		if !twoDigits(s) {
			t.Errorf("twoDigits(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"0a", "a0", "0"} {
		if twoDigits(s) {
			t.Errorf("twoDigits(%q) = true, want false", s)
		}
	}
}
