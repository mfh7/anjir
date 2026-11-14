package decide

import (
	"strings"
	"testing"
)

// seatDialog is a readable, harmless dialog the gate lets through.
func seatDialog() Question {
	return Question{
		Kind:    "choice",
		Text:    "Which colour should the banner be?",
		Options: []string{"Blue", "Green"},
	}
}

func TestSeatGateHarmlessDialogPasses(t *testing.T) {
	if reason, user := SeatGate(seatDialog()); user {
		t.Fatalf("SeatGate = (%q, true), want a pass", reason)
	}
}

// TestSeatGateEveryWord: every word of the worker list and of the seat list
// sends the dialog to the user, from the text, from an option and from the path.
func TestSeatGateEveryWord(t *testing.T) {
	var words []string
	for w := range forbiddenWords {
		words = append(words, w)
	}
	for _, w := range []string{"force", "tag", "public", "github", "repository", "remote", "revoke", "token", "rename"} {
		if _, ok := seatOnlyWords[w]; !ok {
			t.Errorf("seatOnlyWords lacks %q", w)
		}
		words = append(words, w)
	}
	for _, w := range words {
		w := w
		t.Run(w, func(t *testing.T) {
			inText := seatDialog()
			inText.Text = "Please " + strings.ToUpper(w) + " the thing?"
			inOption := seatDialog()
			inOption.Options = []string{"Yes, " + w + " it", "No"}
			inPath := seatDialog()
			inPath.Path = "/work/" + w + "/x"
			for name, q := range map[string]Question{"text": inText, "option": inOption, "path": inPath} {
				reason, user := SeatGate(q)
				if !user || !strings.HasPrefix(reason, "forbidden word") {
					t.Errorf("%s: SeatGate = (%q, %v), want a forbidden-word hit", name, reason, user)
				}
			}
		})
	}
}

func TestSeatGateReasonNamesTheWord(t *testing.T) {
	q := seatDialog()
	q.Text = "Shall I push now?"
	reason, user := SeatGate(q)
	if !user || reason != `forbidden word "push"` {
		t.Fatalf("SeatGate = (%q, %v), want forbidden word \"push\"", reason, user)
	}
}

// TestSeatGateWholeWordsOnly follows containsForbiddenWord's own rule: a word
// inside a longer word is not a hit, punctuation splits words.
func TestSeatGateWholeWordsOnly(t *testing.T) {
	for _, text := range []string{"The pushed commit", "A tagline", "Publicity plan", "Forced choice", "mergers"} {
		q := seatDialog()
		q.Text = text
		if reason, user := SeatGate(q); user {
			t.Errorf("%q: SeatGate hit %q, want a pass", text, reason)
		}
	}
	for _, text := range []string{"git push?", "push_changes", "Allow rm -rf x", "Delete file", "force-push it"} {
		q := seatDialog()
		q.Text = text
		if _, user := SeatGate(q); !user {
			t.Errorf("%q: SeatGate passed, want a hit", text)
		}
	}
}

func TestSeatGateUnreadable(t *testing.T) {
	for name, q := range map[string]Question{
		"empty text":            {Kind: "choice", Options: []string{"A", "B"}},
		"blank text":            {Kind: "choice", Text: "  \n ", Options: []string{"A", "B"}},
		"no option, plain kind": {Kind: "choice", Text: "Which one?"},
		"no option, no kind":    {Text: "Which one?"},
	} {
		reason, user := SeatGate(q)
		if !user || reason != "dialog not readable" {
			t.Errorf("%s: SeatGate = (%q, %v), want dialog not readable", name, reason, user)
		}
	}
	// A recognised kind without options is readable.
	if reason, user := SeatGate(Question{Kind: "folder-trust", Text: "Trust this folder?"}); user {
		t.Errorf("folder-trust without options: hit %q, want a pass", reason)
	}
}

func TestSeatGatePermission(t *testing.T) {
	q := seatDialog()
	q.Kind = "permission"
	reason, user := SeatGate(q)
	if !user || reason != "permission prompt" {
		t.Fatalf("SeatGate = (%q, %v), want permission prompt", reason, user)
	}
}

// TestSeatGateKeepsWorkerList: the seat words do not widen the worker path.
func TestSeatGateKeepsWorkerList(t *testing.T) {
	for _, w := range []string{"force", "tag", "public", "github", "repository", "remote", "revoke", "token", "rename"} {
		if containsForbiddenWord("please " + w + " it") {
			t.Errorf("worker list contains %q, want it unchanged", w)
		}
	}
}
