package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// briefHash matches a sha256 a decision names: the word "sha256", then a
// space, '=' or ':', then 8 to 64 hex digits.
var briefHash = regexp.MustCompile(`(?i)\bsha256[ :=]+([0-9a-f]{8,64})\b`)

// briefSHAs returns the sha256 of the brief file and of the task text, in
// lower-case hex. The shell drops the file's final newline before run sees it,
// so for a file that ends in exactly one newline the file's hash is the hash
// of task plus one newline.
func briefSHAs(task string) (file, text string) {
	return hashHex(task + "\n"), hashHex(task)
}

// hashHex is the lower-case hex sha256 of s.
func hashHex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// briefOKDecision returns the newest decision that lets a brief with these
// hashes start, or 0 when there is none. The decision must be answered, be
// decided by the architect, start its answer with "OK" as a word, and name a
// sha256 in its question or its answer that is a prefix of the file hash or
// the text hash.
func briefOKDecision(ds []ledger.Decision, file, text string) int64 {
	var id int64
	for _, d := range ds {
		if d.ID <= id || d.Open || d.DecidedBy != "architect" || !answerStartsOK(d.Answer) {
			continue
		}
		if namesBriefHash(d.Question, file, text) || namesBriefHash(d.Answer, file, text) {
			id = d.ID
		}
	}
	return id
}

// answerStartsOK reports whether answer starts with "OK" as a word: after the
// two letters comes the end or a character that is not a letter or a digit,
// so "OK.", "OK," and "ok" pass while "OKAY" and "Not OK" do not.
func answerStartsOK(answer string) bool {
	t := strings.TrimSpace(answer)
	if len(t) < 2 || !strings.EqualFold(t[:2], "OK") {
		return false
	}
	rest := t[2:]
	if rest == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

// namesBriefHash reports whether s names a sha256 that is a prefix of file or
// of text. The hex is compared lower-cased, so an upper-case OK matches too.
func namesBriefHash(s, file, text string) bool {
	for _, m := range briefHash.FindAllStringSubmatch(s, -1) {
		h := strings.ToLower(m[1])
		if strings.HasPrefix(file, h) || strings.HasPrefix(text, h) {
			return true
		}
	}
	return false
}

// checkBriefOK refuses a brief that no architect OK names by its sha256, so a
// patched brief needs a new OK. A task that is not a brief, and a repository
// without an architect pane, is never refused. On a pass it prints the file
// hash and the decision on stderr; on a refusal the error names both accepted
// hashes and nothing is recorded.
func (a *App) checkBriefOK(l *ledger.Ledger, task string) error {
	if !briefcheck.IsBrief(task) {
		return nil
	}
	pane, ok, err := l.Setting(architectPaneKey)
	if err != nil {
		return err
	}
	if !ok || strings.TrimSpace(pane) == "" {
		return nil
	}
	ds, err := l.Decisions()
	if err != nil {
		return err
	}
	file, text := briefSHAs(task)
	if id := briefOKDecision(ds, file, text); id > 0 {
		fmt.Fprintf(a.stderr(), "anjir2: brief sha256 %s: architect OK D-%d\n", file[:8], id)
		return nil
	}
	return fmt.Errorf(`run: brief has no architect OK: no decision by the architect starts with "OK" and names sha256 %s (the brief file) or sha256 %s (the task text); a patched brief needs a new OK`, file[:8], text[:8])
}
