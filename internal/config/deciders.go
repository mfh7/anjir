package config

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// DeciderConfig is one [[deciders]] entry of .anjir2/project.toml: a model
// decider the watchdog may ask, in file order (the order of the chain).
// Type is the adapter name; "openai_compat" is the only one.
// BaseURL is the endpoint root, for example https://api.kenari.id/v1.
// Model is the model id sent in the request.
// KeyEnv is the NAME of the environment variable that holds the API key, never
// the key itself; an empty KeyEnv means no key (a local imajev).
// TimeoutSeconds bounds one request; Load sets 20 when the key is absent or 0.
type DeciderConfig struct {
	Name           string `toml:"name"`
	Type           string `toml:"type"`
	BaseURL        string `toml:"base_url"`
	Model          string `toml:"model"`
	KeyEnv         string `toml:"key_env"`
	TimeoutSeconds int    `toml:"timeout_seconds"`
}

const (
	// deciderTypeOpenAICompat is the only decider adapter type.
	deciderTypeOpenAICompat = "openai_compat"
	// defaultDeciderTimeoutSeconds is used when timeout_seconds is absent or 0.
	defaultDeciderTimeoutSeconds = 20
	// maxDeciderTimeoutSeconds is the largest accepted timeout_seconds.
	maxDeciderTimeoutSeconds = 120
	// maxKeyEnvLen is the longest accepted environment variable name.
	maxKeyEnvLen = 64
	// defaultDecideThreshold is used when decide_threshold is absent.
	defaultDecideThreshold = 0.8
)

// keyEnvPattern matches an environment variable NAME, not a key value.
var keyEnvPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// checkDeciders validates the [[deciders]] array: name non-empty, unique
// (case-insensitive) and not the reserved "rules"; type is the one adapter;
// base_url is an absolute http or https URL with a host; model is non-empty;
// key_env, when set, is an environment variable NAME; timeout_seconds is 0
// (default) or 1 to 120. path names the file in the error.
func checkDeciders(p Project, path string) error {
	seen := make(map[string]string) // lower name -> first name
	for i, d := range p.Deciders {
		if d.Name == "" {
			return fmt.Errorf("decider at index %d in %s: name is required", i, path)
		}
		lower := strings.ToLower(d.Name)
		if lower == "rules" {
			return fmt.Errorf("decider %q in %s: the name \"rules\" is reserved for the built-in rules decider", d.Name, path)
		}
		if first, ok := seen[lower]; ok {
			return fmt.Errorf("duplicate decider name %q (also used by %q) in %s", d.Name, first, path)
		}
		seen[lower] = d.Name
		if d.Type != deciderTypeOpenAICompat {
			return fmt.Errorf("decider %q in %s: type must be %q, got %q", d.Name, path, deciderTypeOpenAICompat, d.Type)
		}
		if err := checkDeciderBaseURL(d); err != nil {
			return fmt.Errorf("decider %q in %s: %w", d.Name, path, err)
		}
		if d.Model == "" {
			return fmt.Errorf("decider %q in %s: model is required", d.Name, path)
		}
		if d.KeyEnv != "" && (len(d.KeyEnv) > maxKeyEnvLen || !keyEnvPattern.MatchString(d.KeyEnv)) {
			// Never repeat the value: someone may have pasted the key itself.
			return fmt.Errorf("decider %q in %s: key_env must be the NAME of an environment variable, not the key", d.Name, path)
		}
		if d.TimeoutSeconds < 0 || d.TimeoutSeconds > maxDeciderTimeoutSeconds {
			return fmt.Errorf("decider %q in %s: timeout_seconds must be between 1 and %d, got %d",
				d.Name, path, maxDeciderTimeoutSeconds, d.TimeoutSeconds)
		}
	}
	return nil
}

// checkDeciderBaseURL requires an absolute http or https URL with a host.
func checkDeciderBaseURL(d DeciderConfig) error {
	u, err := url.Parse(d.BaseURL)
	if err != nil {
		return fmt.Errorf("base_url must be an absolute http or https URL with a host")
	}
	if !u.IsAbs() || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("base_url must be an absolute http or https URL with a host, got %q", d.BaseURL)
	}
	return nil
}

// applyDeciderDefaults sets the timeout default and validates the chain.
func applyDeciderDefaults(p *Project, path string) error {
	for i := range p.Deciders {
		if p.Deciders[i].TimeoutSeconds == 0 {
			p.Deciders[i].TimeoutSeconds = defaultDeciderTimeoutSeconds
		}
	}
	return checkDeciders(*p, path)
}
