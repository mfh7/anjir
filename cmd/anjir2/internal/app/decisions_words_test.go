package app

import (
	"strings"
	"testing"
)

// TestAnswerInWordsIsNeverTheYes: words that open with a yes word, recorded
// with no option, do not pass a permission gate.
func TestAnswerInWordsIsNeverTheYes(t *testing.T) {
	useUserNotifier(t, &fakeUserNotifier{}, &noticeSender{})
	repo := t.TempDir()
	id, prefix, l := openQuota(t, repo, New(Opts{}))
	if err := New(Opts{}).AnswerDecisionInWords(repo, id, "ya, tapi besok", "user"); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Opts{QuotaOK: "D-1"}).checkQuotaOK(l, prefix); err == nil || !strings.Contains(err.Error(), "answered without an option letter") {
		t.Errorf("checkQuotaOK = %v; want the refusal of an answer without a letter", err)
	}
}
