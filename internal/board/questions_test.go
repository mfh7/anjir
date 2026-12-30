package board

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestQuestionLinesOnlyOpenOnOneLine(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	ds := []ledger.Decision{
		{ID: 1, Question: "a\nb", Open: true},
		{ID: 2, Question: "done", Answer: "x"},
		{ID: 4, Question: "c", Open: true},
	}
	want := []string{"D-1 a b", "D-4 c"}
	if got := QuestionLines(ds); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := QuestionLines(nil); len(got) != 0 {
		t.Errorf("got %q for none", got)
	}
}

// TestQuestionTimes: Asked holds one time per question, index for index, and
// skips the answered decision between them.
func TestQuestionTimes(t *testing.T) {
	ds := []ledger.Decision{
		{ID: 1, Time: time.Date(2026, time.November, 21, 19, 0, 0, 0, time.UTC), Question: "a", Open: true},
		{ID: 2, Time: time.Date(2026, time.November, 21, 19, 5, 0, 0, time.UTC), Question: "done", Answer: "x"},
		{ID: 3, Time: time.Date(2026, time.November, 21, 19, 10, 0, 0, time.UTC), Question: "b\nc", Open: true},
	}
	want := []time.Time{ds[0].Time, ds[2].Time}
	if got := questionTimes(ds); !reflect.DeepEqual(got, want) {
		t.Errorf("questionTimes = %v, want %v", got, want)
	}
	if got := questionTimes(nil); len(got) != 0 {
		t.Errorf("questionTimes(nil) = %v, want none", got)
	}

	// A real ledger read: the questions and their times line up one for one.
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	answered, err := l.AddOpenDecision("answered?", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AnswerDecision(answered, "yes", "user"); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"first?", "second?"} {
		if _, err := l.AddOpenDecision(q, ""); err != nil {
			t.Fatal(err)
		}
	}
	lines, asked, details := loadQuestions(l)
	if len(lines) != 2 || len(asked) != len(lines) {
		t.Fatalf("loadQuestions = %q, %v; want two questions and two times", lines, asked)
	}
	if len(details) != len(lines) {
		t.Fatalf("loadQuestions details = %q; want %d entries", details, len(lines))
	}
	ds, err = l.Decisions()
	if err != nil {
		t.Fatal(err)
	}
	var openTimes []time.Time
	for _, d := range ds {
		if d.Open {
			openTimes = append(openTimes, d.Time)
		}
	}
	if !reflect.DeepEqual(asked, openTimes) {
		t.Errorf("Asked = %v, want %v", asked, openTimes)
	}
}

// TestLoadQuestionsDetails: Details holds one entry per open question, index
// for index with Questions and Asked; an answered question drops out and a
// question without details gets "".
func TestLoadQuestionsDetails(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	answered, err := l.AddOpenDecisionWithSpec(ledger.OpenDecisionSpec{Question: "answered?", Details: "old details"})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AnswerDecision(answered, "yes", "user"); err != nil {
		t.Fatal(err)
	}
	const details = "first line\nsecond line"
	if _, err := l.AddOpenDecisionWithSpec(ledger.OpenDecisionSpec{Question: "with details?", Details: details}); err != nil {
		t.Fatal(err)
	}
	if _, err := l.AddOpenDecision("without details?", ""); err != nil {
		t.Fatal(err)
	}
	lines, asked, got := loadQuestions(l)
	if len(lines) != 2 || len(asked) != len(lines) || len(got) != len(lines) {
		t.Fatalf("loadQuestions = %q, %v, %q; want two of each", lines, asked, got)
	}
	want := []string{details, ""}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Details = %q, want %q", got, want)
	}
}
