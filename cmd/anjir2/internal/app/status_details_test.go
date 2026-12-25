package app

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestStatusQuestionDetailsHint: an open question with details names the
// command that lists them, a question without details keeps its line, and no
// question keeps the "none" text.
func TestStatusQuestionDetailsHint(t *testing.T) {
	decisions := []ledger.Decision{
		{ID: 1, Open: true, Question: "with\ndetails", Details: "a\nb"},
		{ID: 2, Open: true, Question: "plain question"},
	}
	want := "Questions waiting for the user\n" +
		"D-1 with details (details: anjir2 decision ls --open)\n" +
		"D-2 plain question\n"
	if got := questionsSection(decisions); got != want {
		t.Errorf("questionsSection = %q, want %q", got, want)
	}
	if got := questionsSection(nil); got != "Questions waiting for the user: none\n" {
		t.Errorf("questionsSection(nil) = %q, want the none text", got)
	}
}
