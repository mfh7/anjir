package flow

import (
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
