// Package decide provides the Decider interface and adapters: rules and
// openai_compat (any OpenAI-compatible endpoint, including a local imajev and a
// hosted model such as kenari).
package decide

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Question is what a Decider is asked to answer.
// Kind is "folder-trust", "action" or "choice".
// Path and Worktree are used by folder-trust; Action by action.
// Command is the shell command of a readable permission prompt.
// Reversible is set by the caller from a classification the caller knows.
// The zero value means "not known to be reversible", so a model decider is
// never called for it.
type Question struct {
	Kind       string
	Text       string
	Options    []string
	Command    string
	Path       string
	Worktree   string
	Action     string
	Reversible bool
}

// Answer is what a Decider returns.
// Probability nil means empty (no typed probability).
// Source is the decider name ("rules", "openai_compat", ...).
// Provider and Model are empty for rules.
type Answer struct {
	Choice      string
	Probability *float64
	Source      string
	Provider    string
	Model       string
}

// Decider decides answers to questions.
// Name returns the decider name.
// Decide returns (answer, true, nil) when it answers,
// (empty, false, nil) when it does not answer (not its question),
// or (empty, false, err) when unreachable/broken (caller keeps error text).
type Decider interface {
	Name() string
	Decide(ctx context.Context, q Question) (Answer, bool, error)
}

// Result is what Chain.Decide returns.
type Result struct {
	Answer  Answer
	Decided bool
	Trail   []string
}

// Chain is an ordered list of Deciders.
// The first decider that answers wins.
// A decider that returns an error is skipped and its error is added to Trail.
// A decider that does not answer adds "name: no answer" to Trail.
type Chain struct {
	// Deciders are tried in order.
	Deciders []Decider
	// Threshold is the probability a model answer must reach to act. It
	// applies ONLY to a typed probability: a model decider that returns an
	// Answer with Probability != nil and *Probability < Threshold is not
	// accepted, the trail records "<name>: probability 0.50 below threshold
	// 0.80" and the chain moves on. A model decider with Probability == nil
	// (p=empty, like openai_compat) may act when the question is Reversible,
	// and its answer is recorded with p=empty. Rules answers have no
	// probability and are never blocked by the threshold. Zero means 0.8.
	Threshold float64
}

// threshold returns the effective threshold: Threshold, or 0.8 when zero.
func (c Chain) threshold() float64 {
	if c.Threshold == 0 {
		return 0.8
	}
	return c.Threshold
}

// Decide runs the chain on a question.
// The forbidden-word blocklist is a second layer that applies to every Kind,
// even when Reversible is true: a question whose Action, Text or any Option
// contains a forbidden word reaches no decider and the user decides.
// A model decider (Name != "rules") is called only when Reversible is true;
// otherwise it is skipped and the trail records why. The Rules decider is not
// gated by Reversible.
// A model answer whose Choice contains a forbidden word is refused.
func (c Chain) Decide(ctx context.Context, q Question) (Result, error) {
	var trail []string

	// Second layer: the blocklist applies even when Reversible is true.
	if containsForbiddenWord(q.Action) || containsForbiddenWord(q.Text) {
		return Result{Decided: false, Trail: []string{"forbidden word in question"}}, nil
	}
	for _, opt := range q.Options {
		if containsForbiddenWord(opt) {
			return Result{Decided: false, Trail: []string{"forbidden word in question"}}, nil
		}
	}

	for _, d := range c.Deciders {
		// Check context cancellation at start of each iteration
		if ctx.Err() != nil {
			return Result{Decided: false, Trail: trail}, ctx.Err()
		}

		// Fail closed: a model decider only runs for a question the caller
		// marked reversible. The concrete Rules adapter is not gated.
		if !isRulesDecider(d) && !q.Reversible {
			trail = append(trail, d.Name()+": skipped, not marked reversible")
			continue
		}

		ans, answered, err := d.Decide(ctx, q)

		// Check context cancellation after adapter call
		if ctx.Err() != nil {
			return Result{Decided: false, Trail: trail}, ctx.Err()
		}

		if err != nil {
			// Decider is broken/unreachable; skip and record with truncated name and error
			name := truncateRunes(d.Name(), 120)
			errText := truncateRunes(err.Error(), 120)
			trail = append(trail, name+": "+errText)
			continue
		}
		if !answered {
			// Decider does not answer this question
			trail = append(trail, d.Name()+": no answer")
			continue
		}

		// The threshold applies only to a typed probability. Rules answers
		// have none and are never blocked. A typed probability that is not a
		// number in [0,1] (NaN, an infinity, 1.5) is refused: it fails closed
		// instead of slipping past the comparison.
		if !isRulesDecider(d) && ans.Probability != nil {
			p := *ans.Probability
			if !(p >= 0 && p <= 1) {
				trail = append(trail, fmt.Sprintf("%s: probability %.2f is not between 0 and 1", d.Name(), p))
				continue
			}
			if p < c.threshold() {
				trail = append(trail, fmt.Sprintf("%s: probability %.2f below threshold %.2f",
					d.Name(), p, c.threshold()))
				continue
			}
		}

		// A model answer that itself names a forbidden action is refused.
		if !isRulesDecider(d) && containsForbiddenWord(ans.Choice) {
			trail = append(trail, d.Name()+": refused, forbidden word in answer")
			continue
		}

		return Result{Answer: ans, Decided: true, Trail: trail}, nil
	}

	// Nobody answered - check context one more time
	if ctx.Err() != nil {
		return Result{Decided: false, Trail: trail}, ctx.Err()
	}

	return Result{Decided: false, Trail: trail}, nil
}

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
// Words are split on spaces and punctuation and compared case-insensitively.
func containsForbiddenWord(s string) bool {
	for _, word := range tokenize(s) {
		if _, ok := forbiddenWords[word]; ok {
			return true
		}
	}
	return false
}

// seatOnlyWords are the words the seat gate adds to forbiddenWords (D-77): a
// manager dialog that names one of them goes to the user. The worker list is
// not widened by them.
var seatOnlyWords = map[string]struct{}{
	"force":      {},
	"tag":        {},
	"public":     {},
	"github":     {},
	"repository": {},
	"remote":     {},
	"revoke":     {},
	"token":      {},
	"rename":     {},
}

// SeatGate is the gate in front of every decider for a dialog open in a seat
// pane (D-77, D-98). user is true when the dialog goes to the user and no
// decider may see it: the dialog text, any option or the path holds, as a whole
// word, a word of the worker list or of the seat list; the dialog cannot be
// read whole (no text, or no option and no recognised kind); or it is a
// permission prompt. reason says which. The worker path (Chain.Decide) does not
// use it and keeps its own list.
func SeatGate(q Question) (reason string, user bool) {
	if q.Kind == "permission" {
		return "permission prompt", true
	}
	if strings.TrimSpace(q.Text) == "" {
		return "dialog not readable", true
	}
	if len(q.Options) == 0 && q.Kind != "folder-trust" && q.Kind != "action" {
		return "dialog not readable", true
	}
	fields := append([]string{q.Text, q.Path}, q.Options...)
	for _, f := range fields {
		for _, word := range tokenize(f) {
			if _, ok := forbiddenWords[word]; ok {
				return fmt.Sprintf("forbidden word %q", word), true
			}
			if _, ok := seatOnlyWords[word]; ok {
				return fmt.Sprintf("forbidden word %q", word), true
			}
		}
	}
	return "", false
}

// isRulesDecider reports whether d is the concrete Rules adapter.
// The name alone is not enough: any adapter could claim the name "rules"
// and so bypass the Reversible gate and the answer refusal.
func isRulesDecider(d Decider) bool {
	switch d.(type) {
	case Rules, *Rules:
		return true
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

// containsWord checks if a word appears with word boundaries in s.
// Both s and word should already be lowercased.
func containsWord(s, word string) bool {
	idx := 0
	for idx < len(s) {
		pos := strings.Index(s[idx:], word)
		if pos == -1 {
			return false
		}
		pos += idx
		// Check word boundary before
		if pos > 0 {
			before := s[pos-1]
			if isWordChar(before) {
				idx = pos + 1
				continue
			}
		}
		// Check word boundary after
		end := pos + len(word)
		if end < len(s) {
			after := s[end]
			if isWordChar(after) {
				idx = end
				continue
			}
		}
		return true
	}
	return false
}

func isWordChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
}

// Rules is a decider that answers based on simple rules.
// It answers folder-trust questions (yes when Path is inside Worktree).
// It does NOT answer action questions (forbidden or not).
// It does NOT answer choice questions.
type Rules struct{}

// Name returns "rules".
func (r Rules) Name() string {
	return "rules"
}

// Decide answers folder-trust questions.
// For folder-trust: Choice "yes" when Path is the Worktree or inside it
// (compare cleaned absolute paths with filepath.Rel; a path with .. that leaves
// the worktree, a sibling directory with the same prefix, and empty Worktree
// are NOT inside). Returns (empty, false, nil) for action and choice questions.
func (r Rules) Decide(ctx context.Context, q Question) (Answer, bool, error) {
	if q.Kind != "folder-trust" {
		return Answer{}, false, nil
	}

	if q.Worktree == "" {
		return Answer{}, false, nil
	}

	// Clean and get absolute paths
	pathClean := filepath.Clean(q.Path)
	worktreeClean := filepath.Clean(q.Worktree)

	// Use filepath.Rel to check if path is inside worktree
	rel, err := filepath.Rel(worktreeClean, pathClean)
	if err != nil {
		return Answer{}, false, nil
	}

	// If rel starts with ".." or is ".." or starts with "../", path is outside
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return Answer{}, false, nil
	}

	return Answer{Choice: "yes", Source: "rules"}, true, nil
}

// truncateRunes truncates a string to at most n runes, without breaking UTF-8.
func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}

// EventLine formats an Answer as a single line for the ledger.
// Format: "<kind>: <choice> by <source> (<provider>/<model>) p=<probability>"
// Probability shows "p=empty" for model deciders without probability.
// Rules print no p. At most 200 runes.
func (a Answer) EventLine(q Question) string {
	var sb strings.Builder

	// Start with kind and choice
	sb.WriteString(q.Kind)
	sb.WriteString(": ")
	sb.WriteString(a.Choice)
	sb.WriteString(" by ")
	sb.WriteString(a.Source)

	hasProvider := a.Provider != ""
	hasModel := a.Model != ""
	isModelDecider := hasProvider || hasModel

	// Add provider/model if either is set
	if isModelDecider {
		sb.WriteString(" (")
		if hasProvider {
			sb.WriteString(a.Provider)
		}
		if hasProvider && hasModel {
			sb.WriteString("/")
		}
		if hasModel {
			sb.WriteString(a.Model)
		}
		// If only model is set (no provider), still show it
		if !hasProvider && !hasModel {
			// This case shouldn't happen, but handle it
		}
		sb.WriteString(")")
	}

	// Add probability for model deciders
	if isModelDecider {
		if a.Probability == nil {
			sb.WriteString(" p=empty")
		} else {
			sb.WriteString(fmt.Sprintf(" p=%.2f", *a.Probability))
		}
	}
	// Rules (no provider/model) print no p

	line := truncateRunes(sb.String(), 200)
	return line
}

// UserLine formats a "ask the user" line for the ledger.
// Format: "<kind>: asked the user" plus trail cut to 200 runes total.
func UserLine(q Question, trail []string) string {
	var sb strings.Builder

	sb.WriteString(q.Kind)
	sb.WriteString(": asked the user")

	if len(trail) > 0 {
		trailStr := strings.Join(trail, "; ")
		if trailStr != "" {
			remaining := 200 - sb.Len()
			if remaining > 0 {
				trailStr = truncateRunes(trailStr, remaining)
				sb.WriteString(" (")
				sb.WriteString(trailStr)
				sb.WriteString(")")
			}
		}
	}

	line := truncateRunes(sb.String(), 200)
	return line
}
