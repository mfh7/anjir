package flow

import (
	"context"
	"strings"
)

// reviewSplit is the split review the cap pick chose: part A reads the files
// that are not tests, part B the test files, both on one lane. larger is the
// changed lines of the larger part, the count the lane's cap has to cover.
type reviewSplit struct {
	a, b   splitPart
	larger int
}

// splitPartBlock is the prompt block a split round adds: the paths of its own
// part and what that part judges.
func splitPartBlock(part string, p splitPart) string {
	paths := strings.Join(p.paths, ", ")
	switch part {
	case "A":
		return "\n\nSplit review, part A of two: read and judge the diff of only these files: " +
			paths + "; the test files are read in a separate review; you may open any file as context."
	case "B":
		return "\n\nSplit review, part B of two: read and judge the diff of only these test files: " +
			paths + ": each required test exists, asserts the effect, and passes; read the code as context only; do not judge code files."
	}
	return ""
}

// splitReview runs the two rounds of a split review on the step's lane, part A
// then part B, and records the one verdict they add up to. Part B always
// follows a parsed part A verdict, OK or blocking, so the one fix gets every
// finding; a part that fails ends the review there, before the other starts.
func (d Deps) splitReview(ctx context.Context, s reviewStep, prompt string) (verdict, error) {
	va, err := d.reviewer(ctx, s, reviewRound{
		prompt:        prompt + splitPartBlock("A", s.split.a),
		label:         "reviewer part A",
		stage:         "review",
		verdictPrefix: "A: ",
		verdictKind:   "review-part",
		fallback:      true,
	})
	if err != nil {
		return verdict{}, err
	}
	vb, err := d.reviewer(ctx, s, reviewRound{
		prompt:        prompt + splitPartBlock("B", s.split.b),
		label:         "reviewer part B",
		stage:         "review",
		verdictPrefix: "B: ",
		verdictKind:   "review-part",
		fallback:      true,
	})
	if err != nil {
		return verdict{}, err
	}
	c := combineSplit(va, vb)
	// The combined verdict is the last event the "reviewed" checkpoint names.
	if err := s.note("verdict", c.line); err != nil {
		return verdict{}, d.stopReview(ctx, s, seat{}, err.Error(), err.Error(), err)
	}
	return c, nil
}

// combineSplit folds the two part verdicts into the one verdict the fix and the
// land act on: OK only when both parts are OK, and otherwise one blocking line
// naming each blocking part in order. The text keeps both reviews, A first, and
// is the findings of the one fix.
func combineSplit(a, b verdict) verdict {
	text := "part A review (code files):\n" + a.text + "\n\npart B review (test files):\n" + b.text
	if a.ok && b.ok {
		return verdict{ok: true, line: "VERDICT: OK", text: text}
	}
	var parts []string
	if !a.ok {
		parts = append(parts, "part A: "+strings.TrimSpace(strings.TrimPrefix(a.line, "VERDICT: blocking:")))
	}
	if !b.ok {
		parts = append(parts, "part B: "+strings.TrimSpace(strings.TrimPrefix(b.line, "VERDICT: blocking:")))
	}
	return verdict{line: "VERDICT: blocking: " + strings.Join(parts, "; "), text: text}
}
