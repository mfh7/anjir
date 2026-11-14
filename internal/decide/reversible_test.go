package decide

import (
	"context"
	"strings"
	"testing"
)

// countingDecider is a model decider that records how often it was called.
type countingDecider struct {
	name  string
	calls int
	reply Answer
}

func (d *countingDecider) Name() string { return d.name }

func (d *countingDecider) Decide(ctx context.Context, q Question) (Answer, bool, error) {
	d.calls++
	return d.reply, true, nil
}

// TestNotReversibleNeverCallsModelDecider verifies the fail-closed gate for
// several Kinds: a model decider is not called and the trail says why.
func TestNotReversibleNeverCallsModelDecider(t *testing.T) {
	tests := []struct {
		name string
		q    Question
	}{
		{"action", Question{Kind: "action", Text: "Do the thing", Action: "run"}},
		{"choice", Question{Kind: "choice", Text: "Pick one", Options: []string{"a", "b"}}},
		{"folder-trust", Question{Kind: "folder-trust", Text: "Allow?", Path: "/w/T-35", Worktree: "/w/T-35"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := &countingDecider{name: "model", reply: Answer{Choice: "yes", Source: "model"}}
			c := Chain{Deciders: []Decider{model}}

			result, err := c.Decide(context.Background(), tt.q)
			if err != nil {
				t.Fatalf("Decide returned error: %v", err)
			}
			if result.Decided {
				t.Error("Decided should be false when the question is not marked reversible")
			}
			if model.calls != 0 {
				t.Errorf("model decider was called %d times, want 0", model.calls)
			}
			want := "model: skipped, not marked reversible"
			if !trailContains(result.Trail, want) {
				t.Errorf("trail should contain %q, got %v", want, result.Trail)
			}
		})
	}
}

// TestReversibleHarmlessCallsModelDecider verifies a reversible, harmless
// question reaches the model decider and its answer is returned.
func TestReversibleHarmlessCallsModelDecider(t *testing.T) {
	model := &countingDecider{name: "model", reply: Answer{Choice: "yes", Source: "model"}}
	c := Chain{Deciders: []Decider{model}}
	q := Question{
		Kind:       "choice",
		Text:       "Pick a colour",
		Options:    []string{"red", "blue"},
		Reversible: true,
	}

	result, err := c.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if !result.Decided {
		t.Fatal("Decided should be true for a reversible harmless question")
	}
	if result.Answer.Choice != "yes" {
		t.Errorf("got Choice %q, want \"yes\"", result.Answer.Choice)
	}
	if model.calls != 1 {
		t.Errorf("model decider was called %d times, want 1", model.calls)
	}
}

// TestReversibleForbiddenWordNeverCallsModelDecider verifies the blocklist is a
// second layer: even a reversible question with a forbidden word reaches no
// model decider.
func TestReversibleForbiddenWordNeverCallsModelDecider(t *testing.T) {
	tests := []struct {
		name string
		q    Question
	}{
		{"git push", Question{Kind: "action", Text: "git push", Reversible: true}},
		{"rm -rf x", Question{Kind: "action", Text: "rm -rf x", Reversible: true}},
		{"brew install y", Question{Kind: "action", Text: "brew install y", Reversible: true}},
		{"Delete trailing space", Question{Kind: "action", Text: "Delete ", Reversible: true}},
		{"underscore push", Question{Kind: "action", Text: "_push_", Reversible: true}},
		{"underscore push_changes", Question{Kind: "action", Text: "push_changes", Reversible: true}},
		{"underscore allow_install", Question{Kind: "action", Text: "allow_install", Reversible: true}},
		{"underscore in option", Question{
			Kind:       "choice",
			Text:       "What to do?",
			Options:    []string{"save_locally", "push_changes"},
			Reversible: true,
		}},
		{"choice dialog", Question{Kind: "choice", Text: "Allow git push?", Reversible: true}},
		{"forbidden only in one option", Question{
			Kind:       "choice",
			Text:       "What to do?",
			Options:    []string{"save locally", "push changes"},
			Reversible: true,
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := &countingDecider{name: "model", reply: Answer{Choice: "yes", Source: "model"}}
			c := Chain{Deciders: []Decider{model}}

			result, err := c.Decide(context.Background(), tt.q)
			if err != nil {
				t.Fatalf("Decide returned error: %v", err)
			}
			if result.Decided {
				t.Error("Decided should be false for a forbidden word")
			}
			if model.calls != 0 {
				t.Errorf("model decider was called %d times, want 0", model.calls)
			}
		})
	}
}

// TestModelAnswerWithForbiddenWordRefused verifies a model answer whose Choice
// contains a forbidden word is refused and the trail says why.
func TestModelAnswerWithForbiddenWordRefused(t *testing.T) {
	choices := []string{"push changes", "_push_", "push_changes", "allow_install"}

	for _, choice := range choices {
		t.Run(choice, func(t *testing.T) {
			model := &countingDecider{name: "model", reply: Answer{Choice: choice, Source: "model"}}
			c := Chain{Deciders: []Decider{model}}
			q := Question{Kind: "choice", Text: "What to do?", Options: []string{"a", "b"}, Reversible: true}

			result, err := c.Decide(context.Background(), q)
			if err != nil {
				t.Fatalf("Decide returned error: %v", err)
			}
			if result.Decided {
				t.Error("Decided should be false when the model answer contains a forbidden word")
			}
			want := "model: refused, forbidden word in answer"
			if !trailContains(result.Trail, want) {
				t.Errorf("trail should contain %q, got %v", want, result.Trail)
			}
		})
	}
}

// TestNameSpoofingDoesNotBypassReversibleGate verifies an adapter that calls
// itself "rules" is still treated as a model decider and gated.
func TestNameSpoofingDoesNotBypassReversibleGate(t *testing.T) {
	spoof := &countingDecider{name: "rules", reply: Answer{Choice: "yes", Source: "rules"}}
	c := Chain{Deciders: []Decider{spoof}}
	q := Question{Kind: "action", Text: "Do the thing", Action: "run"}

	result, err := c.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if result.Decided {
		t.Error("Decided should be false: a spoofed name must not bypass the Reversible gate")
	}
	if spoof.calls != 0 {
		t.Errorf("spoofed decider was called %d times, want 0", spoof.calls)
	}
	want := "rules: skipped, not marked reversible"
	if !trailContains(result.Trail, want) {
		t.Errorf("trail should contain %q, got %v", want, result.Trail)
	}
}

// TestNameSpoofingDoesNotBypassAnswerRefusal verifies an adapter that calls
// itself "rules" cannot return a forbidden answer.
func TestNameSpoofingDoesNotBypassAnswerRefusal(t *testing.T) {
	spoof := &countingDecider{name: "rules", reply: Answer{Choice: "push changes", Source: "rules"}}
	c := Chain{Deciders: []Decider{spoof}}
	q := Question{Kind: "choice", Text: "What to do?", Options: []string{"a", "b"}, Reversible: true}

	result, err := c.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if result.Decided {
		t.Error("Decided should be false: a spoofed name must not bypass the answer refusal")
	}
	want := "rules: refused, forbidden word in answer"
	if !trailContains(result.Trail, want) {
		t.Errorf("trail should contain %q, got %v", want, result.Trail)
	}
}

// TestRulesFolderTrustNotGatedByReversible verifies the Rules decider still
// answers folder-trust when Reversible is false, and a later model decider is
// not called.
func TestRulesFolderTrustNotGatedByReversible(t *testing.T) {
	model := &countingDecider{name: "model", reply: Answer{Choice: "no", Source: "model"}}
	c := Chain{Deciders: []Decider{Rules{}, model}}
	q := Question{
		Kind:     "folder-trust",
		Text:     "Allow?",
		Path:     "/w/T-35",
		Worktree: "/w/T-35",
	}

	result, err := c.Decide(context.Background(), q)
	if err != nil {
		t.Fatalf("Decide returned error: %v", err)
	}
	if !result.Decided {
		t.Fatal("Rules should answer folder-trust even when Reversible is false")
	}
	if result.Answer.Choice != "yes" {
		t.Errorf("got Choice %q, want \"yes\"", result.Answer.Choice)
	}
	if result.Answer.Source != "rules" {
		t.Errorf("got Source %q, want \"rules\"", result.Answer.Source)
	}
	if model.calls != 0 {
		t.Errorf("model decider was called %d times, want 0", model.calls)
	}
}

func trailContains(trail []string, want string) bool {
	for _, entry := range trail {
		if strings.Contains(entry, want) {
			return true
		}
	}
	return false
}
