package decide

import (
	"context"
	"math"
	"strings"
	"testing"
)

// prob returns a pointer to p, for a typed probability answer.
func prob(p float64) *float64 { return &p }

// typedDecider answers a choice question with a typed probability.
func typedDecider(name string, p float64) fakeDecider {
	return fakeDecider{name: name, fn: func(context.Context, Question) (Answer, bool, error) {
		return Answer{Choice: "yes", Probability: prob(p), Source: name, Provider: "host", Model: "m"}, true, nil
	}}
}

// emptyProbDecider answers a choice question with p=empty.
func emptyProbDecider(name string) fakeDecider {
	return fakeDecider{name: name, fn: func(context.Context, Question) (Answer, bool, error) {
		return Answer{Choice: "yes", Source: name, Provider: "host", Model: "m"}, true, nil
	}}
}

func choiceQ(reversible bool) Question {
	return Question{Kind: "choice", Text: "pick one", Options: []string{"yes", "no"}, Reversible: reversible}
}

// A typed probability at or above the threshold acts.
func TestChainTypedProbabilityAtThresholdActs(t *testing.T) {
	c := Chain{Deciders: []Decider{typedDecider("m", 0.95)}, Threshold: 0.8}
	res, err := c.Decide(context.Background(), choiceQ(true))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Decided || res.Answer.Choice != "yes" {
		t.Fatalf("result = %+v, want a decision", res)
	}
}

// A typed probability below the threshold is refused with the trail text and
// the chain moves on.
func TestChainTypedProbabilityBelowThresholdIsRefused(t *testing.T) {
	c := Chain{Deciders: []Decider{typedDecider("m", 0.5)}, Threshold: 0.8}
	res, err := c.Decide(context.Background(), choiceQ(true))
	if err != nil {
		t.Fatal(err)
	}
	if res.Decided {
		t.Fatalf("result = %+v, want no decision", res)
	}
	want := "m: probability 0.50 below threshold 0.80"
	if len(res.Trail) != 1 || res.Trail[0] != want {
		t.Fatalf("trail = %q, want [%q]", res.Trail, want)
	}
}

// The chain moves on to the next decider after a below-threshold answer.
func TestChainBelowThresholdFallsThrough(t *testing.T) {
	c := Chain{Deciders: []Decider{typedDecider("low", 0.5), typedDecider("high", 0.9)}, Threshold: 0.8}
	res, err := c.Decide(context.Background(), choiceQ(true))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Decided || res.Answer.Source != "high" {
		t.Fatalf("result = %+v, want the high decider", res)
	}
}

// p=empty may act when the question is reversible, and is recorded with p=empty.
func TestChainEmptyProbabilityActsWhenReversible(t *testing.T) {
	c := Chain{Deciders: []Decider{emptyProbDecider("m")}, Threshold: 0.8}
	res, err := c.Decide(context.Background(), choiceQ(true))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Decided || res.Answer.Probability != nil {
		t.Fatalf("result = %+v, want a decision with p=empty", res)
	}
	if line := res.Answer.EventLine(choiceQ(true)); !strings.Contains(line, "p=empty") {
		t.Fatalf("event line = %q, want p=empty", line)
	}
}

// p=empty never acts when the question is not reversible.
func TestChainEmptyProbabilityNeverActsWhenIrreversible(t *testing.T) {
	c := Chain{Deciders: []Decider{emptyProbDecider("m")}, Threshold: 0.8}
	res, err := c.Decide(context.Background(), choiceQ(false))
	if err != nil {
		t.Fatal(err)
	}
	if res.Decided {
		t.Fatalf("result = %+v, want no decision", res)
	}
	if len(res.Trail) != 1 || !strings.Contains(res.Trail[0], "not marked reversible") {
		t.Fatalf("trail = %q", res.Trail)
	}
}

// Rules answers have no probability and are never blocked by the threshold.
func TestChainRulesIgnoresThreshold(t *testing.T) {
	c := Chain{Deciders: []Decider{Rules{}}, Threshold: 1}
	q := Question{Kind: "folder-trust", Path: "/w/T-37", Worktree: "/w/T-37"}
	res, err := c.Decide(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Decided || res.Answer.Choice != "yes" {
		t.Fatalf("result = %+v, want the rules answer", res)
	}
}

// A zero Threshold means 0.8.
func TestChainZeroThresholdMeansDefault(t *testing.T) {
	c := Chain{Deciders: []Decider{typedDecider("m", 0.75)}}
	res, err := c.Decide(context.Background(), choiceQ(true))
	if err != nil {
		t.Fatal(err)
	}
	if res.Decided {
		t.Fatalf("result = %+v, want 0.75 refused by the 0.8 default", res)
	}
	if len(res.Trail) != 1 || !strings.Contains(res.Trail[0], "below threshold 0.80") {
		t.Fatalf("trail = %q", res.Trail)
	}

	c = Chain{Deciders: []Decider{typedDecider("m", 0.85)}}
	res, err = c.Decide(context.Background(), choiceQ(true))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Decided {
		t.Fatalf("result = %+v, want 0.85 accepted by the 0.8 default", res)
	}
}

// A typed probability that is not a number in [0,1] fails closed: it is
// refused with a trail line and the chain moves on.
func TestChainInvalidProbabilityFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name string
		p    float64
	}{
		{"NaN", math.NaN()},
		{"+Inf", math.Inf(1)},
		{"-Inf", math.Inf(-1)},
		{"1.5", 1.5},
		{"-1", -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Chain{Deciders: []Decider{typedDecider("m", tc.p)}, Threshold: 0.8}
			res, err := c.Decide(context.Background(), choiceQ(true))
			if err != nil {
				t.Fatal(err)
			}
			if res.Decided {
				t.Fatalf("result = %+v, want no decision for probability %v", res, tc.p)
			}
			if len(res.Trail) != 1 || !strings.Contains(res.Trail[0], "is not between 0 and 1") {
				t.Fatalf("trail = %q, want a refusal naming the invalid probability", res.Trail)
			}
		})
	}
}

// An invalid probability does not stop the chain: the next decider still acts.
func TestChainInvalidProbabilityFallsThrough(t *testing.T) {
	c := Chain{Deciders: []Decider{typedDecider("bad", math.NaN()), typedDecider("good", 0.9)}, Threshold: 0.8}
	res, err := c.Decide(context.Background(), choiceQ(true))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Decided || res.Answer.Source != "good" {
		t.Fatalf("result = %+v, want the good decider", res)
	}
}
