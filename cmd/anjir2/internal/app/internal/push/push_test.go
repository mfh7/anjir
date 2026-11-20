package push

import (
	"strings"
	"testing"
)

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
