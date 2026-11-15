package config_test

import (
	"strings"
	"testing"
)

// languageSentence is the sentence PromptProfile adds after the duties.
func languageSentence(language string) string {
	return "Write every message, report, comment, commit message and file in " + language + "; quote the user's words verbatim in their own language."
}

// TestRunPromptNamesSeatLanguage: a project without the key takes the built-in
// default English, and the sentence sits after the duties and before the profile.
func TestRunPromptNamesSeatLanguage(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, "")
	if err != nil {
		t.Fatal(err)
	}
	s, ok := p.Seat("code-writer")
	if !ok {
		t.Fatal("Seat(code-writer) is missing")
	}
	if s.Language != "English" {
		t.Errorf("Language = %q, want English", s.Language)
	}
	duties := "You are " + s.Position + " on this team. Your duties: " + s.Duties + "."
	want := duties + " " + languageSentence("English") + " " + s.Profile
	if got := s.PromptProfile(); got != want {
		t.Errorf("PromptProfile = %q, want %q", got, want)
	}
}

// TestProjectSeatLanguageOverrides: [language] seats in the project replaces
// the built-in default in the prompt.
func TestProjectSeatLanguageOverrides(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, "\n[language]\nseats = \"Bahasa Indonesia\"\n")
	if err != nil {
		t.Fatal(err)
	}
	s, _ := p.Seat("code-writer")
	if s.Language != "Bahasa Indonesia" {
		t.Errorf("Language = %q, want Bahasa Indonesia", s.Language)
	}
	if !strings.Contains(s.PromptProfile(), languageSentence("Bahasa Indonesia")) {
		t.Errorf("PromptProfile = %q, want the language sentence", s.PromptProfile())
	}
}

// TestTextRuleOverrideKeepsLanguage: a project text_rule replaces the default
// text rule and leaves the language sentence in the prompt.
func TestTextRuleOverrideKeepsLanguage(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, "\n[language]\nseats = \"Deutsch\"\n\n[seats.code-writer]\ntext_rule = \"custom rule\"\n")
	if err != nil {
		t.Fatal(err)
	}
	s, _ := p.Seat("code-writer")
	if s.TextRule != "custom rule" {
		t.Errorf("TextRule = %q, want custom rule", s.TextRule)
	}
	if !strings.Contains(s.PromptProfile(), languageSentence("Deutsch")) {
		t.Errorf("PromptProfile = %q, want the language sentence", s.PromptProfile())
	}
}

// TestConfigRejectsEmptySeatLanguage: an explicitly empty value is a load
// error that names the key.
func TestConfigRejectsEmptySeatLanguage(t *testing.T) {
	isolateHome(t)
	_, err := loadSeats(t, "\n[language]\nseats = \"\"\n")
	if err == nil || !strings.Contains(err.Error(), "language.seats") {
		t.Fatalf("Load error = %v, want it to name language.seats", err)
	}
}

// TestConfigRejectsMultiLineSeatLanguage: a value with a newline is a load
// error, so it can never reach a prompt or a typed line.
func TestConfigRejectsMultiLineSeatLanguage(t *testing.T) {
	isolateHome(t)
	_, err := loadSeats(t, "\n[language]\nseats = \"\"\"English\nGerman\"\"\"\n")
	if err == nil || !strings.Contains(err.Error(), "language.seats") {
		t.Fatalf("Load error = %v, want it to name language.seats", err)
	}
}
