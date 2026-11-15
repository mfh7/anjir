package flow

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func bptr(b bool) *bool { return &b }

func TestAPIClassifyAndLabel(t *testing.T) {
	for _, c := range []struct {
		name      string
		r         APIRecord
		transient bool
		label     string
	}{
		{"key false", APIRecord{Status: 500, Transient: bptr(false)}, false, "500"},
		{"key true", APIRecord{Status: 429, Transient: bptr(true)}, true, "429"},
		{"key true no status", APIRecord{Transient: bptr(true)}, true, "unknown"},
		{"usage limit", APIRecord{Status: 429, Code: "usage_limit_reached"}, false, "usage_limit_reached"},
		{"usage limit with key true", APIRecord{Code: "usage_limit_reached", Transient: bptr(true)}, false, "usage_limit_reached"},
		{"credits", APIRecord{Code: "model_requires_usage_credits"}, false, "model_requires_usage_credits"},
		{"401", APIRecord{Status: 401}, false, "401"},
		{"403", APIRecord{Status: 403}, false, "403"},
		{"403 with key true", APIRecord{Status: 403, Transient: bptr(true)}, false, "403"},
		{"429 without key", APIRecord{Status: 429}, false, "429"},
		{"400", APIRecord{Status: 400}, false, "400"},
		{"status 0", APIRecord{}, false, "unknown"},
		{"500 no key", APIRecord{Status: 500}, true, "500"},
		{"503 no key", APIRecord{Status: 503}, true, "503"},
		{"529 no key", APIRecord{Status: 529}, true, "529"},
		{"500 key true", APIRecord{Status: 500, Transient: bptr(true)}, true, "500"},
		{"503 key false", APIRecord{Status: 503, Transient: bptr(false)}, false, "503"},
		{"529 key false", APIRecord{Status: 529, Transient: bptr(false)}, false, "529"},
		{"code beats status", APIRecord{Status: 503, Code: "overloaded"}, true, "overloaded"},
	} {
		if got := apiTransient(c.r); got != c.transient {
			t.Errorf("%s: transient = %v, want %v", c.name, got, c.transient)
		}
		if got := apiLabel(c.r); got != c.label {
			t.Errorf("%s: label = %q, want %q", c.name, got, c.label)
		}
	}
}

func TestAPIEpisodeKey(t *testing.T) {
	at := time.Date(2026, 11, 13, 5, 0, 0, 0, time.UTC)
	if apiEpisodeKey(APIRecord{ID: "a", At: at}) == apiEpisodeKey(APIRecord{ID: "b", At: at}) {
		t.Error("different ids share a key")
	}
	if apiEpisodeKey(APIRecord{At: at}) == apiEpisodeKey(APIRecord{At: at.Add(time.Second)}) {
		t.Error("different timestamps without an id share a key")
	}
	if apiEpisodeKey(APIRecord{ID: "a", At: at}) != apiEpisodeKey(APIRecord{ID: "a", At: at.Add(time.Hour)}) {
		t.Error("the id alone must decide")
	}
}

func TestAPILabelFallsBackToText(t *testing.T) {
	text := "The ChatGPT user has reached their usage limit\n\task the user"
	text += strings.Repeat("x", 120-len([]rune(text)))
	if n := len([]rune(text)); n != 120 {
		t.Fatalf("rune count = %d, want 120", n)
	}
	wantText := strings.NewReplacer("\n", " ", "\t", " ").Replace(text)
	wantText = string([]rune(wantText)[:80])
	got := apiLabel(APIRecord{Text: text})
	if got != strconv.Quote(wantText) {
		t.Errorf("label = %q, want %q", got, strconv.Quote(wantText))
	}
	if strings.ContainsAny(got, "\n\t") {
		t.Errorf("label %q holds a newline or a tab", got)
	}
	if unq, err := strconv.Unquote(got); err != nil || len([]rune(unq)) != 80 {
		t.Errorf("label %q: unquote = %q, %v; want 80 runes", got, unq, err)
	}
	if got, want := apiLabel(APIRecord{Code: "usage_limit_reached", Text: text}), "usage_limit_reached"; got != want {
		t.Errorf("code with text = %q, want %q", got, want)
	}
	if got, want := apiLabel(APIRecord{Status: 429, Text: text}), "429"; got != want {
		t.Errorf("status with text = %q, want %q", got, want)
	}
	if got, want := apiLabel(APIRecord{}), "unknown"; got != want {
		t.Errorf("empty record = %q, want %q", got, want)
	}
}
