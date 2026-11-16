package app

import (
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/decide"
)

// BuildChain turns the project configuration into the decider chain: rules
// first, then one openai_compat decider per [[deciders]] entry in file order,
// then the user (no decider answers). The threshold comes from the project.
// With no [[deciders]] the chain is rules only, so nothing reaches the network
// by default; there is no built-in default model decider.
func BuildChain(p config.Project) decide.Chain {
	c := decide.Chain{
		Deciders:  []decide.Decider{decide.Rules{}},
		Threshold: p.DecideThreshold,
	}
	for _, d := range p.Deciders {
		c.Deciders = append(c.Deciders, decide.OpenAICompat{
			Label:   d.Name,
			BaseURL: d.BaseURL,
			Model:   d.Model,
			KeyEnv:  d.KeyEnv,
			Timeout: time.Duration(d.TimeoutSeconds) * time.Second,
		})
	}
	return c
}
