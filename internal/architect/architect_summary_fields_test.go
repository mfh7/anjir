package architect

import (
	"strings"
	"testing"
)

// longTitle is about 2000 runes with line breaks in it.
func longTitle() string {
	return strings.Repeat("title word\nand more\r\n", 100)
}

// TestSummaryKeepsEveryFieldForLongTitle: a 2000-rune title does not push the
// tier, result, commit or findings out of the summary.
func TestSummaryKeepsEveryFieldForLongTitle(t *testing.T) {
	l := summaryFixture(t)
	title := longTitle()
	id := newTask(t, l, title, "reviewed")
	_ = l.AddEvent(id, "verdict", "VERDICT: ok\nno findings")
	_ = l.AddEvent(id, "merge", `landed t/9 into main as "long"`)
	setStatus(t, l, id, "done")

	fake := &fakePaneSender{}
	feed(t, fake, l, "a")
	if len(fake.calls) != 1 {
		t.Fatalf("calls = %v, want one", fake.calls)
	}
	text := fake.calls[0].text
	for _, part := range []string{
		"T-1 " + cutLine(title, summaryTitleRunes),
		" | tier reviewed | landed | ",
		`landed t/9 into main as "long"`,
		" | VERDICT: ok no findings",
	} {
		if !strings.Contains(text, part) {
			t.Errorf("summary %q lacks %q", text, part)
		}
	}
	if n := utf8Len(text); n > MaxMessageRunes {
		t.Errorf("summary is %d runes, want at most %d", n, MaxMessageRunes)
	}
}

// TestSummaryTitleOf120RunesIsWhole: a title of exactly 120 runes is kept whole.
func TestSummaryTitleOf120RunesIsWhole(t *testing.T) {
	l := summaryFixture(t)
	title := strings.Repeat("é", summaryTitleRunes)
	id := newTask(t, l, title, "one-shot")
	setStatus(t, l, id, "stopped")

	fake := &fakePaneSender{}
	feed(t, fake, l, "a")
	want := "T-1 " + title + " | tier one-shot | stopped | no commit | no review verdict"
	if len(fake.calls) != 1 || fake.calls[0].text != want {
		t.Fatalf("calls = %v, want %q", fake.calls, want)
	}
}

// TestSummaryLongestCommitAndFindingsKeepFindings: the longest allowed commit
// and findings lines with a 2000-rune title still end with the findings field.
func TestSummaryLongestCommitAndFindingsKeepFindings(t *testing.T) {
	l := summaryFixture(t)
	id := newTask(t, l, longTitle(), "reviewed")
	merge := strings.Repeat("m", summaryCommitRunes+50)
	verdict := strings.Repeat("v", summaryFindingsRunes+50)
	_ = l.AddEvent(id, "merge", merge)
	_ = l.AddEvent(id, "verdict", verdict)
	setStatus(t, l, id, "done")

	fake := &fakePaneSender{}
	feed(t, fake, l, "a")
	if len(fake.calls) != 1 {
		t.Fatalf("calls = %v, want one", fake.calls)
	}
	text := fake.calls[0].text
	wantEnd := " | " + strings.Repeat("m", summaryCommitRunes) + " | " + strings.Repeat("v", summaryFindingsRunes)
	if !strings.HasSuffix(text, wantEnd) {
		t.Errorf("summary %q does not end with %q", text, wantEnd)
	}
	if n := utf8Len(text); n > MaxMessageRunes {
		t.Errorf("summary is %d runes, want at most %d", n, MaxMessageRunes)
	}
}
