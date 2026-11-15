package flow

import (
	"context"
	"strings"
	"testing"
)

// TestSpecChildPromptsCarryParentUserRules: a spec child's writer and reviewer
// prompts hold the parent's user rules blocks.
func TestSpecChildPromptsCarryParentUserRules(t *testing.T) {
	const writerRules = "U-1 writer-rule\nwords: writer words\n"
	const reviewerRules = "U-2 reviewer-rule\nwords: reviewer words\n"
	planText := `[[ticket]]
id = "a"
title = "A"
prompt = "do a"
tier = "reviewed"
`
	s := newSpecRun(t, "# Spec\n", planText)
	e := s.e
	var reviewerPrompts []string
	inner := e.herdr.onRun
	e.herdr.onRun = func(dir string, argv []string) {
		prompt := argv[len(argv)-1]
		if strings.Contains(prompt, "VERDICT: OK or VERDICT: blocking:") {
			reviewerPrompts = append(reviewerPrompts, prompt)
		}
		inner(dir, argv)
	}
	req := specReq()
	req.WriterUserRules = writerRules
	req.ReviewerUserRules = reviewerRules
	if _, err := Run(context.Background(), e.deps, e.repo, e.project, req); err != nil {
		t.Fatalf("Run: %v", err)
	}
	writerPrompt, ok := s.prompts["T-2"]
	if !ok {
		t.Fatalf("child T-2 never launched; prompts = %v", s.prompts)
	}
	if !strings.Contains(writerPrompt, writerRules) {
		t.Errorf("child writer prompt lacks the parent's writer rules:\n%s", writerPrompt)
	}
	if len(reviewerPrompts) != 1 {
		t.Fatalf("reviewer launches = %d, want 1", len(reviewerPrompts))
	}
	if !strings.Contains(reviewerPrompts[0], reviewerRules) {
		t.Errorf("child reviewer prompt lacks the parent's reviewer rules:\n%s", reviewerPrompts[0])
	}
}
