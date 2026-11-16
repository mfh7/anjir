package watchdog

import (
	"context"
	"strings"

	"github.com/mfh7/anjir/v2/internal/decide"
)

// forbiddenWords are words that must always go to the user.
var forbiddenWords = map[string]struct{}{
	"delete":     {},
	"install":    {},
	"push":       {},
	"merge":      {},
	"force-push": {},
	"remove":     {},
	"rm":         {},
	"uninstall":  {},
	"publish":    {},
	"release":    {},
}

// containsForbiddenWord reports whether s contains a forbidden word.
func containsForbiddenWord(s string) bool {
	for _, word := range tokenize(s) {
		if _, ok := forbiddenWords[word]; ok {
			return true
		}
	}
	return false
}

// tokenize lowercases s and splits it into words on spaces and punctuation.
func tokenize(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !isWordRune(r)
	})
}

// isWordRune reports whether r is a letter or digit. Underscore is punctuation
// here, so "push_changes" splits into "push" and "changes".
func isWordRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// evaluateUserQuestion evaluates a user question against rules (g, h).
// Ignores rules with blank Contains matchers.
func evaluateUserQuestion(q UserQuestion, rules []Rule) Action {
	// Row h: Forbidden word in question - escalate
	if containsForbiddenWord(q.Text) {
		return Action{
			Kind:   "escalate",
			Task:   q.ID,
			Reason: "needs the user",
		}
	}

	// Row g: First matching rule wins (ignore blank Contains)
	for _, rule := range rules {
		// Ignore rules with empty or whitespace-only Contains
		if strings.TrimSpace(rule.Contains) == "" {
			continue
		}
		if strings.Contains(strings.ToLower(q.Text), strings.ToLower(rule.Contains)) {
			return Action{
				Kind:   "answer",
				Task:   q.ID,
				Text:   rule.Answer,
				Rule:   rule.Name,
				Reason: "rule " + rule.Name + " answered question " + q.ID,
			}
		}
	}

	return Action{Kind: "none"}
}

// Resolve runs a question through a decide chain and returns an action.
// An answered question gives Action{Kind: "answer", Text: the Choice, Question: &q}
// plus the event line from Answer.EventLine(q).
// An undecided question gives Action{Kind: "escalate", Reason: "needs the user"}.
func Resolve(ctx context.Context, chain decide.Chain, q decide.Question) (Action, string) {
	// A tool permission prompt never reaches a decider: the harness or the
	// user answers it, so the chain is not consulted and nothing is typed.
	if q.Kind == "permission" {
		return Action{
			Kind:     "escalate",
			Reason:   "permission prompt waits for the user",
			Question: &q,
		}, decide.UserLine(q, nil)
	}
	result, err := chain.Decide(ctx, q)
	if err != nil {
		return Action{
			Kind:     "escalate",
			Reason:   "needs the user",
			Question: &q,
		}, decide.UserLine(q, append(result.Trail, err.Error()))
	}

	if result.Decided {
		eventLine := result.Answer.EventLine(q)
		return Action{
			Kind:     "answer",
			Text:     result.Answer.Choice,
			Question: &q,
		}, eventLine
	}

	return Action{
		Kind:     "escalate",
		Reason:   "needs the user",
		Question: &q,
	}, decide.UserLine(q, result.Trail)
}
